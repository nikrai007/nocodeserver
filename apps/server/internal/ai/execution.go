package ai

import (
 "context"
 "errors"
 "net/http"
 "os"
 "strings"
 "time"

 "nocodeserver/server/internal/execution"
)

// ExecutionAccess is operator-configured. Never infer a principal from model text/body.
type ExecutionAccess func(*http.Request)(string,[]string)
func(h *Handler)WithExecution(service *execution.Service,access ExecutionAccess)*Handler{
 h.execution=service;h.executionAccess=access;return h
}
func(h *Handler)executionRoute(w http.ResponseWriter,r *http.Request){
 principal,targets:="",[]string(nil)
 if h.executionAccess!=nil{principal,targets=h.executionAccess(r)}
 available:=h.execution!=nil&&principal!=""&&len(targets)>0
 if r.Method=="GET"&&r.URL.Path=="/api/ai/execution/capabilities"{
  respond(w,200,map[string]any{"available":available,"policy":execution.PolicyVersion,"serverIds":targets,"requiresApproval":true});return
 }
 if !available{fail(w,403,"approved diagnostics are unavailable for this operator");return}
 if r.Method=="GET"&&r.URL.Path=="/api/ai/execution/plans"{
  targetID:=r.URL.Query().Get("serverId")
  if !h.execution.Allowed(principal,targetID){fail(w,403,"target permission denied");return}
  ids,err:=h.execution.Store.RecentIDs(r.Context(),principal,targetID);if err!=nil{fail(w,500,"unable to list jobs");return}
  plans:=[]execution.Plan{}
  for _,id:=range ids{p,err:=h.execution.Get(r.Context(),principal,id);if err==nil{p.Output="";plans=append(plans,p)}}
  respond(w,200,map[string]any{"plans":plans});return
 }
 if r.Method=="POST"&&r.URL.Path=="/api/ai/execution/plans"{
  h.proposeExecution(w,r,principal);return
 }
 parts:=strings.Split(strings.TrimPrefix(r.URL.Path,"/api/ai/execution/plans/"),"/")
 if len(parts)==0||len(parts[0])!=32{fail(w,404,"plan not found");return}
 id:=parts[0]
 ctx,cancel:=context.WithTimeout(r.Context(),10*time.Second);defer cancel()
 if r.Method=="GET"&&len(parts)==1 {
  plan,err:=h.execution.Get(ctx,principal,id);if err!=nil{fail(w,404,"plan unavailable");return};respond(w,200,plan);return
 }
 if r.Method=="POST"&&len(parts)==2&&parts[1]=="approve"{
  var input struct{Digest string `json:"digest"`}
  if decode(w,r,&input)!=nil{fail(w,400,"invalid approval");return}
  if err:=h.execution.Approve(ctx,principal,id,input.Digest);err!=nil{fail(w,409,"approval rejected: plan expired, changed, already used, target unavailable or jobs busy");return}
  respond(w,202,map[string]string{"status":"running"});return
 }
 if r.Method=="POST"&&len(parts)==2&&parts[1]=="cancel"{
  if err:=h.execution.Cancel(ctx,principal,id);err!=nil{fail(w,409,"job cannot be cancelled; refresh its status");return}
  respond(w,202,map[string]string{"status":"cancellation_requested"});return
 }
 fail(w,404,"execution route not found")
}
func(h *Handler)proposeExecution(w http.ResponseWriter,r *http.Request,principal string){
 var input struct{ServerID string `json:"serverId"`;ConfigRevision string `json:"configRevision"`;Objective string `json:"objective"`}
 if decode(w,r,&input)!=nil||len(input.Objective)>4000||strings.TrimSpace(input.Objective)==""{fail(w,400,"enter a diagnostic objective up to 4000 bytes");return}
 if !h.execution.Allowed(principal,input.ServerID){fail(w,403,"target permission denied");return}
 target,err:=h.execution.Resolve(r.Context(),input.ServerID)
 if err!=nil||!target.Connected{fail(w,409,"target unavailable");return}
 c,key,err:=h.store.Load(r.Context());if err!=nil||!c.Configured||c.Revision!=input.ConfigRevision{fail(w,409,"provider changed or unavailable");return}
 if ValidateConfig(c,os.Getenv("NOCODE_AI_ALLOWED_HOSTS"))!=nil{fail(w,400,"provider endpoint not approved");return}
 select{case h.slots<-struct{}{}:defer func(){<-h.slots}();default:fail(w,429,"AI is busy");return}
 ctx,cancel:=context.WithTimeout(r.Context(),90*time.Second);defer cancel()
 raw:=""
 err=h.provider.Stream(ctx,c,key,[]Message{{Role:"system",Content:execution.PlannerPrompt},{Role:"user",Content:input.Objective}},func(text string)error{
  if len(raw)+len(text)>8192{return errors.New("plan too large")};raw+=text;return nil
 })
 if err!=nil{fail(w,502,"unable to generate a diagnostic plan");return}
 actions,err:=execution.ParseActions(raw)
 if err!=nil{fail(w,422,"This request cannot be expressed using the available read-only diagnostics. Use Assist for guidance.");return}
 plan,err:=h.execution.Propose(ctx,principal,input.ServerID,input.ConfigRevision,actions)
 if err!=nil{fail(w,409,"unable to create plan; reload provider and target state");return}
 respond(w,201,plan)
}

