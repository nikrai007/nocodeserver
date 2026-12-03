package archive

import (
 "context"
 "errors"
 "sync"
 "sync/atomic"
 "testing"
 "time"
)

type guardedRunner struct {
 started,cancelled chan struct{}
 startOnce,cancelOnce sync.Once
 denied atomic.Bool
}

func (r *guardedRunner) CheckAccess(string) error {
 if r.denied.Load() {return errors.New("not owned")};return nil
}

func (r *guardedRunner) Stream(ctx context.Context,_ string,_ string,_ func(string))([]byte,error) {
 r.startOnce.Do(func(){close(r.started)})
 <-ctx.Done()
 r.cancelOnce.Do(func(){close(r.cancelled)})
 return nil,ctx.Err()
}

func TestArchiveLifetimeAndOwnership(t *testing.T) {
 for _,reason:=range []string{"logout","close"} {t.Run(reason,func(t *testing.T){
  runner:=&guardedRunner{started:make(chan struct{}),cancelled:make(chan struct{})}
  service:=New(runner,nil);defer service.Close()
  var expired atomic.Bool
  job,err:=service.StartGuarded("server","/tmp/input.zip","",ModeHere,func(context.Context)error{if expired.Load(){return errors.New("expired")};return nil})
  if err!=nil {t.Fatal(err)}
  select{case <-runner.started:case <-time.After(time.Second):t.Fatal("job did not start")}
  if reason=="logout" {expired.Store(true)}else{service.Close()}
  select{case <-runner.cancelled:case <-time.After(4*time.Second):t.Fatal("non-detached job survived logout/close")}
  runner.denied.Store(true)
  if _,err:=service.Get("server",job.ID);err==nil {t.Fatal("revoked owner read job")}
  if _,err:=service.Resolve("server",job.ID,PolicyReplace);err==nil {t.Fatal("revoked owner resumed job")}
  if _,err:=service.Cancel("server",job.ID);err==nil {t.Fatal("revoked owner controlled job")}
  runner.denied.Store(false)
  service.Close()
  if _,err:=service.Start("server","/tmp/input.zip","",ModeHere);!errors.Is(err,ErrClosed) {t.Fatalf("closed service accepted job: %v",err)}
 })}
}
