package main

import (
 "context"
 "crypto/sha256"
 "database/sql"
 "encoding/hex"
 "encoding/json"
 "errors"
 "log"
 "net/http"
 "os"
 "strings"
 "time"

 "nocodeserver/server/internal/ai"
 "nocodeserver/server/internal/api"
 "nocodeserver/server/internal/crypto"
 "nocodeserver/server/internal/execution"
 "nocodeserver/server/internal/servers"
)

func setupExecution(sqlDB *sql.DB,cipher crypto.Cipher,svc *servers.Service,aiStore *ai.Store)(*execution.Service,ai.ExecutionAccess,func()){
 store:=&execution.Store{DB:sqlDB,Cipher:cipher}
 recoveryCtx,recoveryCancel:=context.WithTimeout(context.Background(),10*time.Second)
 recoveryErr:=store.Recover(recoveryCtx);recoveryCancel()
 if recoveryErr!=nil{log.Print("ai.execution.disabled recovery_failed");return nil,nil,func(){}}
 stopMaintenance:=store.Maintain()
 if os.Getenv("NOCODE_AI_EXECUTION_ENABLED")!="1"{return nil,nil,stopMaintenance}
 policy,err:=execution.ParsePolicy(os.Getenv("NOCODE_AI_EXECUTION_POLICY"))
 if err!=nil{log.Print("ai.execution.disabled invalid_policy");return nil,nil,stopMaintenance}
 pool:=svc.Pool()
 fingerprint:=func(server servers.Public,sessionIdentity,pinned string)string{
  raw,_:=json.Marshal([]any{server.ID,server.Host,server.Port,server.Username,server.AuthType,server.UpdatedAt,sessionIdentity,pinned})
  sum:=sha256.Sum256(raw);return hex.EncodeToString(sum[:])
 }
 resolve:=func(ctx context.Context,id string)(execution.Target,error){
  server,err:=svc.Get(ctx,id);if err!=nil{return execution.Target{},err}
  identity,_,err:=pool.DiagnosticSession(id,policy.HostKeys[id]);if err!=nil{return execution.Target{},err}
  return execution.Target{ID:id,Label:server.Name,Host:server.Host,Port:server.Port,Username:server.Username,Connected:server.Connected,Fingerprint:fingerprint(server,identity,policy.HostKeys[id])},nil
 }
 run:=func(ctx context.Context,target execution.Target,command string)(string,error){
  server,err:=svc.Get(ctx,target.ID);if err!=nil{return "",err}
  identity,runner,err:=pool.DiagnosticSession(target.ID,policy.HostKeys[target.ID]);if err!=nil{return "",err}
  if fingerprint(server,identity,policy.HostKeys[target.ID])!=target.Fingerprint{return "",errors.New("target identity changed")}
  return runner(ctx,command)
 }
 service:=execution.NewService(store,resolve,func(ctx context.Context)(string,error){c,_,err:=aiStore.Load(ctx);if err==nil&&!c.Configured{err=errors.New("provider unavailable")};return c.Revision,err},policy.Allowed,run)
 access:=func(r *http.Request)(string,[]string){
  principal,ok:=executionPrincipal(r)
  if !ok{return "",nil}
  return principal,policy.Targets(principal)
 }
 return service,access,stopMaintenance
}

// executionPrincipal consumes authenticated identity established by NCS middleware.
// It never infers an identity from arbitrary headers when a gateway is configured.
func executionPrincipal(r *http.Request)(string,bool){
 if strings.TrimSpace(os.Getenv("NOCODE_LOCAL_AUTH_TOKEN"))!="" {
  // Desktop execution still requires the local auth header; URL-token auth is not accepted.
  if r.Header.Get(api.LocalAuthHeader)==""{return "",false}
  identity,ok:=api.RequestIdentity(r)
  if !ok||identity.Kind!=api.IdentityDesktop{return "",false}
  return identity.Name,true
 }
 if api.WebGatewayEnabled(){
  identity,ok:=api.RequestIdentity(r)
  if !ok||identity.Kind!=api.IdentityGateway||len(identity.Name)>128{return "",false}
  return identity.Name,true
 }
 if os.Getenv("NOCODE_AI_TRUSTED_PROXY")=="1" {
  header:=strings.TrimSpace(os.Getenv("NOCODE_AI_EXECUTION_PRINCIPAL_HEADER"))
  if header!="" {
   principal:=strings.TrimSpace(r.Header.Get(header))
   if principal!=""&&len(principal)<=128{return principal,true}
  }
 }
 return "",false
}
