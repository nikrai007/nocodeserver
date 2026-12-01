package execution

import (
 "context"
 "errors"
 "log"
 "sync"
 "time"
)

type Resolver func(context.Context,string)(Target,error)
type Runner func(context.Context,Target,string)(string,error)
type Service struct {
 Store *Store
 Resolve Resolver
 Revision func(context.Context)(string,error)
 Allowed func(string,string)bool
 Run Runner
 mu sync.Mutex
 cancels map[string]context.CancelFunc
 slots chan struct{}
 closing bool
 wg sync.WaitGroup
}
func NewService(store *Store,resolve Resolver,revision func(context.Context)(string,error),allowed func(string,string)bool,run Runner)*Service{
 return &Service{Store:store,Resolve:resolve,Revision:revision,Allowed:allowed,Run:run,cancels:map[string]context.CancelFunc{},slots:make(chan struct{},2)}
}
func(s *Service)Propose(ctx context.Context,owner,targetID,revision string,actions []Action)(Plan,error){
 if owner==""||!s.Allowed(owner,targetID){return Plan{},errors.New("diagnostic permission denied")}
 if len(actions)==0||len(actions)>MaxActions{return Plan{},errors.New("invalid action count")}
 target,err:=s.Resolve(ctx,targetID);if err!=nil||!target.Connected{return Plan{},errors.New("target unavailable")}
 active,err:=s.Revision(ctx);if err!=nil||active!=revision{return Plan{},errors.New("provider changed")}
 p,err:=NewPlan(owner,target,revision,actions);if err!=nil{return p,err}
 err=s.Store.Create(ctx,p);return p,err
}
func(s *Service)Get(ctx context.Context,owner,id string)(Plan,error){
 p,err:=s.Store.Get(ctx,owner,id);if err!=nil{return p,err}
 if !s.Allowed(owner,p.Target.ID){return Plan{},errors.New("diagnostic permission denied")}
 if p.Status=="pending"&&time.Now().Unix()>=p.ExpiresAt {
  if _,err=s.Store.Transition(ctx,p,"pending","expired","","approval_expired");err!=nil{return Plan{},err}
  return s.Store.Get(ctx,owner,id)
 }
 return p,nil
}
func(s *Service)Approve(ctx context.Context,owner,id,digest string)error{
 p,err:=s.Get(ctx,owner,id);if err!=nil{return err}
 if p.Status!="pending"||p.Digest!=digest||p.Policy!=PolicyVersion||!p.ValidDigest(){return ErrConflict}
 target,err:=s.Resolve(ctx,p.Target.ID)
 if err!=nil||!target.Connected||target.Fingerprint!=p.Target.Fingerprint{return errors.New("target changed; create a new plan")}
 revision,err:=s.Revision(ctx);if err!=nil||revision!=p.ProviderRevision{return errors.New("provider changed; create a new plan")}
 s.mu.Lock();defer s.mu.Unlock()
 if s.closing{return errors.New("backend is stopping")}
 select{case s.slots<-struct{}{}:default:return errors.New("diagnostic jobs are busy")}
 claimed,err:=s.Store.Transition(ctx,p,"pending","running","","")
 if err!=nil||!claimed{<-s.slots;if err!=nil{return err};return ErrConflict}
 jobCtx,cancel:=context.WithTimeout(context.Background(),60*time.Second)
 s.cancels[p.ID]=cancel;s.wg.Add(1)
 go s.execute(jobCtx,cancel,p)
 return nil
}
func(s *Service)execute(ctx context.Context,cancel context.CancelFunc,p Plan){
 defer s.wg.Done()
 defer func(){cancel();s.mu.Lock();delete(s.cancels,p.ID);s.mu.Unlock();<-s.slots}()
 status,code,output:="succeeded","",""
 for _,action:=range p.Actions {
  if ctx.Err()!=nil{status,code="cancelled","cancellation_requested";break}
  // Recheck permission, target and provider before every action, not just at approval.
  target,err:=s.Resolve(ctx,p.Target.ID)
  revision,revisionErr:=s.Revision(ctx)
  if err!=nil||revisionErr!=nil||!target.Connected||target.Fingerprint!=p.Target.Fingerprint||!s.Allowed(p.Owner,p.Target.ID)||revision!=p.ProviderRevision{status,code="failed","scope_changed";break}
  command,err:=action.Command();if err!=nil{status,code="failed","invalid_action";break}
  actionCtx,actionCancel:=context.WithTimeout(ctx,15*time.Second)
  result,runErr:=s.Run(actionCtx,target,command)
  timedOut:=errors.Is(actionCtx.Err(),context.DeadlineExceeded)
  actionCancel()
  if len(result)>32768{result=result[:32768];runErr=errors.New("output limit")}
  output+="["+action.Kind+"]\n"+result+"\n"
  if len(output)>65536{output=output[:65536];status,code="failed","output_limit";break}
  if timedOut{status,code="timed_out","action_timeout";break}
  if runErr!=nil{status,code="failed","action_failed";break}
 }
 if errors.Is(ctx.Err(),context.DeadlineExceeded){status,code="timed_out","job_timeout"}else if ctx.Err()!=nil{status,code="cancelled","cancellation_requested"}
 finishCtx,finishCancel:=context.WithTimeout(context.Background(),5*time.Second);defer finishCancel()
 // If cancellation raced with completion, cancellation wins in the durable state.
 changed,err:=s.Store.Transition(finishCtx,p,"running",status,output,code)
 if err==nil&&!changed{status="cancelled";_,err=s.Store.Transition(finishCtx,p,"cancelling","cancelled",output,"cancellation_requested")}
 if err!=nil{log.Printf("ai.execution.persist_failed job_id=%s",p.ID);return}
 log.Printf("ai.execution.finished job_id=%s status=%s",p.ID,status)
}
func(s *Service)Cancel(ctx context.Context,owner,id string)error{
 p,err:=s.Get(ctx,owner,id);if err!=nil{return err}
 switch p.Status {
 case "pending":
  changed,err:=s.Store.Transition(ctx,p,"pending","cancelled","","user_cancelled");if err!=nil{return err};if !changed{return ErrConflict};return nil
 case "running":
  // Serialize against worker cleanup and new approvals.
  s.mu.Lock();defer s.mu.Unlock()
  changed,err:=s.Store.Transition(ctx,p,"running","cancelling","","cancellation_requested");if err!=nil{return err};if !changed{return ErrConflict}
  if cancel:=s.cancels[p.ID];cancel!=nil{cancel()}else{
   _,err=s.Store.Transition(ctx,p,"cancelling","interrupted","","no_active_worker")
   return err
  };return nil
 case "cancelling","cancelled":return nil
 default:return ErrConflict
 }
}
func(s *Service)Close(){
 s.mu.Lock();s.closing=true;for _,cancel:=range s.cancels{cancel()};s.mu.Unlock();s.wg.Wait()
}
