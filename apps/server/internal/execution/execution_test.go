package execution

import (
 "context"
 "path/filepath"
 "strings"
 "sync"
 "sync/atomic"
 "testing"
 "time"

 "nocodeserver/server/internal/crypto"
 "nocodeserver/server/internal/db"
)
func testService(t *testing.T,run Runner)*Service{
 t.Helper()
 sqlDB,err:=db.OpenConfig(db.Config{Backend:db.StorageSQLite,SQLitePath:filepath.Join(t.TempDir(),"ncs.db")});if err!=nil{t.Fatal(err)}
 if err=db.MigrateBackend(context.Background(),sqlDB,db.StorageSQLite);err!=nil{t.Fatal(err)}
 cipher,err:=crypto.New(strings.Repeat("ab",32));if err!=nil{t.Fatal(err)}
 service:=NewService(&Store{DB:sqlDB,Cipher:cipher},func(context.Context,string)(Target,error){return Target{ID:"s1",Label:"Staging",Fingerprint:"session1",Connected:true},nil},func(context.Context)(string,error){return "rev1",nil},func(owner,id string)bool{return owner=="alice"&&id=="s1"},run)
 t.Cleanup(func(){service.Close();sqlDB.Close()})
 return service
}
func TestCatalogRejectsArbitraryCommands(t *testing.T){
 for _,raw:=range []string{
  `{"actions":[{"kind":"shell","command":"rm -rf /"}]}`,
  `{"actions":[{"kind":"uptime","service":"unexpected"}]}`,
  `{"actions":[{"kind":"service-status","service":"nginx;id"}]}`,
  `{"actions":[{"kind":"service-status","service":"--help"}]}`,
  `{"actions":[]} trailing`,
 }{if _,err:=ParseActions(raw);err==nil{t.Fatal("accepted unsafe plan",raw)}}
 actions,err:=ParseActions(`{"actions":[{"kind":"service-status","service":"nginx.service"}]}`)
 if err!=nil{t.Fatal(err)}
 command,_:=actions[0].Command();if command!="/usr/bin/systemctl show --no-pager --property=ActiveState,SubState -- 'nginx.service'"{t.Fatal(command)}
}
func TestOneApprovalExecutesOnceAndScopesOwner(t *testing.T){
 var calls atomic.Int32
 started:=make(chan struct{});release:=make(chan struct{})
 s:=testService(t,func(ctx context.Context,target Target,command string)(string,error){calls.Add(1);close(started);select{case <-release:return "output",nil;case <-ctx.Done():return "",ctx.Err()}})
 p,err:=s.Propose(context.Background(),"alice","s1","rev1",[]Action{{Kind:"uptime"}});if err!=nil{t.Fatal(err)}
 if _,err=s.Get(context.Background(),"bob",p.ID);err==nil{t.Fatal("cross-owner read")}
 if err=s.Approve(context.Background(),"bob",p.ID,p.Digest);err==nil{t.Fatal("cross-owner approve")}
 var wg sync.WaitGroup;var accepted atomic.Int32
 for i:=0;i<2;i++{wg.Add(1);go func(){defer wg.Done();if s.Approve(context.Background(),"alice",p.ID,p.Digest)==nil{accepted.Add(1)}}()}
 wg.Wait()
 select{case <-started:case <-time.After(time.Second):t.Fatal("runner did not start")}
 if calls.Load()!=1||accepted.Load()!=1{t.Fatal("duplicate execution")}
 close(release)
}
func TestApprovalRejectsChangedTargetProviderAndExpiry(t *testing.T){
 s:=testService(t,func(context.Context,Target,string)(string,error){t.Fatal("must not run");return "",nil})
 propose:=func()Plan{p,err:=s.Propose(context.Background(),"alice","s1","rev1",[]Action{{Kind:"uptime"}});if err!=nil{t.Fatal(err)};return p}
 p:=propose()
 s.Revision=func(context.Context)(string,error){return "rev2",nil}
 if s.Approve(context.Background(),"alice",p.ID,p.Digest)==nil{t.Fatal("provider binding ignored")}
 s.Revision=func(context.Context)(string,error){return "rev1",nil}
 s.Resolve=func(context.Context,string)(Target,error){return Target{ID:"s1",Connected:true,Fingerprint:"changed"},nil}
 if s.Approve(context.Background(),"alice",p.ID,p.Digest)==nil{t.Fatal("target binding ignored")}
 s.Resolve=func(context.Context,string)(Target,error){return Target{ID:"s1",Connected:true,Fingerprint:"session1"},nil}
 s.Store.DB.Exec(`UPDATE ai_execution_plans SET expires_at=0 WHERE id=$1`,p.ID)
 if s.Approve(context.Background(),"alice",p.ID,p.Digest)==nil{t.Fatal("expiry ignored")}
}
func TestEncryptedOutputAuditAndRecovery(t *testing.T){
 s:=testService(t,func(context.Context,Target,string)(string,error){return "",nil})
 p,err:=s.Propose(context.Background(),"alice","s1","rev1",[]Action{{Kind:"uptime"}});if err!=nil{t.Fatal(err)}
 if ok,err:=s.Store.Transition(context.Background(),p,"pending","running","","");err!=nil||!ok{t.Fatal(err)}
 if ok,err:=s.Store.Transition(context.Background(),p,"running","succeeded","private-output","");err!=nil||!ok{t.Fatal(err)}
 var encrypted string;s.Store.DB.QueryRow(`SELECT output_cipher FROM ai_execution_plans WHERE id=$1`,p.ID).Scan(&encrypted)
 if encrypted==""||strings.Contains(encrypted,"private-output"){t.Fatal("plaintext output")}
 loaded,err:=s.Get(context.Background(),"alice",p.ID);if err!=nil||loaded.Output!="private-output"{t.Fatal("result roundtrip failed")}
 var events int;s.Store.DB.QueryRow(`SELECT count(*) FROM ai_execution_events WHERE plan_id=$1`,p.ID).Scan(&events);if events!=3{t.Fatal("missing transactional audit")}
 pending,_:=s.Propose(context.Background(),"alice","s1","rev1",[]Action{{Kind:"uptime"}})
 running,_:=s.Propose(context.Background(),"alice","s1","rev1",[]Action{{Kind:"uptime"}})
 s.Store.Transition(context.Background(),running,"pending","running","","")
 if err:=s.Store.Recover(context.Background());err!=nil{t.Fatal(err)}
 pending,_=s.Store.Get(context.Background(),"alice",pending.ID);running,_=s.Store.Get(context.Background(),"alice",running.ID)
 if pending.Status!="expired"||running.Status!="interrupted"{t.Fatal("unsafe recovery states")}
}
func TestCancelPendingNeverRuns(t *testing.T){
 s:=testService(t,func(context.Context,Target,string)(string,error){t.Fatal("cancelled plan executed");return "",nil})
 p,_:=s.Propose(context.Background(),"alice","s1","rev1",[]Action{{Kind:"uptime"}})
 if err:=s.Cancel(context.Background(),"alice",p.ID);err!=nil{t.Fatal(err)}
 if s.Approve(context.Background(),"alice",p.ID,p.Digest)==nil{t.Fatal("cancelled approval replay")}
}
func TestPolicyRequiresExplicitGrantAndPin(t *testing.T){
 if _,err:=ParsePolicy(`{"grants":{"alice":["s1"]}}`);err==nil{t.Fatal("missing host key accepted")}
 p,err:=ParsePolicy(`{"grants":{"alice":["s1"]},"hostKeys":{"s1":"SHA256:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"}}`);if err!=nil{t.Fatal(err)}
 if !p.Allowed("alice","s1")||p.Allowed("bob","s1")||p.Allowed("alice","s2"){t.Fatal("scope bypass")}
}

func TestActiveCancellationStopsWorker(t *testing.T) {
 started:=make(chan struct{})
 s:=testService(t,func(ctx context.Context,_ Target,_ string)(string,error){close(started);<-ctx.Done();return "partial",ctx.Err()})
 p,err:=s.Propose(context.Background(),"alice","s1","rev1",[]Action{{Kind:"uptime"}})
 if err!=nil{t.Fatal(err)}
 if err=s.Approve(context.Background(),"alice",p.ID,p.Digest);err!=nil{t.Fatal(err)}
 select{case <-started:case <-time.After(time.Second):t.Fatal("worker not started")}
 if err=s.Cancel(context.Background(),"alice",p.ID);err!=nil{t.Fatal(err)}
 s.Close()
 result,err:=s.Store.Get(context.Background(),"alice",p.ID)
 if err!=nil||result.Status!="cancelled"{t.Fatalf("unexpected terminal state %s: %v",result.Status,err)}
 if s.Approve(context.Background(),"alice",p.ID,p.Digest)==nil{t.Fatal("cancelled job replayed")}
}
