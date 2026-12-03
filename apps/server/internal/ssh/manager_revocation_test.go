package sshx

import (
 "context"
 "errors"
 "net"
 "sync"
 "sync/atomic"
 "testing"
 "time"

 "golang.org/x/crypto/ssh"
)

// A real loopback SSH handshake pauses inside password authentication. No
// external server or command is used, and production dialing needs no test hook.
func revocationSSH(t *testing.T, sessionOpened func()) (Config, <-chan struct{}, func(), *atomic.Int32, <-chan struct{}, string) {
 t.Helper()
 entered, release, disconnected := make(chan struct{}), make(chan struct{}), make(chan struct{})
 var enterOnce, releaseOnce, disconnectOnce sync.Once
 resume := func() { releaseOnce.Do(func(){close(release)}) }
 var commands atomic.Int32
 config := &ssh.ServerConfig{PasswordCallback:func(ssh.ConnMetadata,[]byte)(*ssh.Permissions,error){
  enterOnce.Do(func(){close(entered)})
  <-release
  return nil,nil
 }}
 signer:=testClientSigner(t)
 config.AddHostKey(signer)
 listener,err:=net.Listen("tcp","127.0.0.1:0")
 if err!=nil {t.Fatal(err)}
 t.Cleanup(func(){resume();listener.Close()})
 go func(){
  for {
   raw,err:=listener.Accept();if err!=nil{return}
   go func(){
    defer raw.Close()
    _=raw.SetDeadline(time.Now().Add(10*time.Second))
    conn,channels,requests,err:=ssh.NewServerConn(raw,config)
    if err!=nil{return}
    defer conn.Close()
    go ssh.DiscardRequests(requests)
    go func(){
     for incoming:=range channels {
      if incoming.ChannelType()!="session"{incoming.Reject(ssh.UnknownChannelType,"unsupported");continue}
      if sessionOpened!=nil {sessionOpened()}
      channel,requests,err:=incoming.Accept();if err!=nil{continue}
      go func(){
       defer channel.Close()
       for request:=range requests {
        if request.Type=="exec" {commands.Add(1)}
        if request.WantReply {_=request.Reply(false,nil)}
       }
      }()
     }
    }()
    _=conn.Wait()
    disconnectOnce.Do(func(){close(disconnected)})
   }()
  }
 }()
 host,port:=splitAddr(t,listener.Addr().String())
 return Config{Host:host,Port:port,Username:"test"},entered,resume,&commands,disconnected,ssh.FingerprintSHA256(signer.PublicKey())
}

func TestManagerRevocationDuringDial(t *testing.T) {
 for _,operation:=range []string{"ensure","run","stream"} {
  for _,revoke:=range []bool{false,true} {
   suffix:="close";if revoke{suffix="revoke"}
   t.Run(operation+"/"+suffix,func(t *testing.T){
    cfg,entered,resume,commands,disconnected,_:=revocationSSH(t,nil)
    var allowed atomic.Bool;allowed.Store(true)
    denied:=errors.New("not owned")
    pool:=NewAuthorizedPool(func(string)(Config,AuthMethod,error){return cfg,PasswordAuth{Password:"test"},nil},func(string)error{
     if !allowed.Load(){return denied};return nil
    })
    t.Cleanup(pool.DisconnectAll)
    manager,err:=pool.Manager("owned");if err!=nil{t.Fatal(err)}
    result:=make(chan error,1)
    go func(){
     var err error
     switch operation {
     case "ensure":_,err=manager.Ensure()
     case "run":_,err=manager.Run("must-not-execute")
     case "stream":_,err=manager.Stream(context.Background(),"must-not-execute",func(string){})
     }
     result<-err
    }()
    select{case <-entered:case <-time.After(5*time.Second):t.Fatal("dial did not reach authentication gate")}
    if revoke {
     allowed.Store(false)
     if err:=pool.CheckAccess("owned");!errors.Is(err,denied){t.Fatal("revocation not applied")}
    }else if err:=manager.Close();err!=nil{t.Fatal(err)}
    resume()
    select{case err:=<-result:if err==nil{t.Fatal("closed in-flight connection was returned or dispatched")};case <-time.After(5*time.Second):t.Fatal("dial did not finish")}
    manager.mu.Lock();published:=manager.client!=nil;manager.mu.Unlock()
    if published||commands.Load()!=0{t.Fatal("revoked connection was published or dispatched")}
    select{case <-disconnected:case <-time.After(5*time.Second):t.Fatal("discarded dial left an SSH connection open")}
    if !revoke {
     // Close invalidates pending work, but a later explicit legacy reconnect is valid.
     if _,err:=manager.Ensure();err!=nil{t.Fatalf("later reconnect failed: %v",err)}
    } else {
     if _,err:=manager.Ensure();!errors.Is(err,denied){t.Fatal("retained manager bypassed revoked scope")}
    }
   })
  }
 }
}

func TestManagerRechecksBeforeCommandDispatch(t *testing.T) {
 for _,operation:=range []string{"run","stream"} {t.Run(operation,func(t *testing.T){
  var allowed atomic.Bool;allowed.Store(true)
  cfg,_,resume,commands,_,_:=revocationSSH(t,func(){allowed.Store(false)})
  resume()
  denied:=errors.New("not owned")
  pool:=NewAuthorizedPool(func(string)(Config,AuthMethod,error){return cfg,PasswordAuth{Password:"test"},nil},func(string)error{
   if !allowed.Load(){return denied};return nil
  })
  t.Cleanup(pool.DisconnectAll)
  var err error
  if operation=="run" {_,err=pool.Run("owned","must-not-execute")} else {_,err=pool.Stream(context.Background(),"owned","must-not-execute",func(string){})}
  if !errors.Is(err,denied)||commands.Load()!=0 {t.Fatal("ownership change during session open bypassed command check")}
 })}
}

func TestDiagnosticRechecksAfterSessionOpen(t *testing.T) {
 var allowed atomic.Bool;allowed.Store(true)
 cfg,_,resume,commands,_,fingerprint:=revocationSSH(t,func(){allowed.Store(false)})
 resume()
 denied:=errors.New("not owned")
 pool:=NewAuthorizedPool(func(string)(Config,AuthMethod,error){return cfg,PasswordAuth{Password:"test"},nil},func(string)error{
  if !allowed.Load(){return denied};return nil
 })
 t.Cleanup(pool.DisconnectAll)
 if _,err:=pool.Ensure("owned");err!=nil{t.Fatal(err)}
 _,run,err:=pool.DiagnosticSession("owned",fingerprint)
 if err!=nil{t.Fatal(err)}
 ctx,cancel:=context.WithTimeout(context.Background(),5*time.Second);defer cancel()
 if _,err:=run(ctx,"must-not-execute");!errors.Is(err,denied)||commands.Load()!=0 {
  t.Fatal("ownership change during diagnostic session open bypassed command check")
 }
}
