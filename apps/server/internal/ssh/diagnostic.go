package sshx

import (
 "context"
 "crypto/rand"
 "encoding/hex"
 "errors"
 "sync"
 "net"
 "fmt"

 "golang.org/x/crypto/ssh"
)

// DiagnosticSession captures the identity and credentials of an already-connected target.
// The returned runner owns a separate pinned transport; it never follows a replacement target.
func(p *Pool)DiagnosticSession(id,pinnedFingerprint string)(string,func(context.Context,string)(string,error),error){
 if pinnedFingerprint==""{return "",nil,errors.New("trusted host fingerprint required")}
 p.mu.Lock();manager:=p.sessions[id];p.mu.Unlock()
 if manager==nil{return "",nil,errors.New("target not connected")}
 manager.mu.Lock()
 client:=manager.client
 if client==nil||manager.status!=StatusOnline{manager.mu.Unlock();return "",nil,errors.New("target not connected")}
 if manager.diagnosticClient!=client {
  var token [16]byte
  if _,err:=rand.Read(token[:]);err!=nil{manager.mu.Unlock();return "",nil,err}
  manager.diagnosticClient=client;manager.diagnosticID=hex.EncodeToString(token[:])
 }
 identity:=manager.diagnosticID
 cfg,auth:=manager.cfg,manager.auth
 manager.mu.Unlock()
 return identity,func(ctx context.Context,command string)(string,error){return runDiagnostic(ctx,cfg,auth,pinnedFingerprint,command)},nil
}

type diagnosticBuffer struct {mu sync.Mutex;data []byte;limit int;truncated bool;cancel context.CancelFunc}
func(b *diagnosticBuffer)Write(data []byte)(int,error){
 b.mu.Lock();defer b.mu.Unlock()
 remaining:=b.limit-len(b.data)
 if remaining>len(data){remaining=len(data)}
 b.data=append(b.data,data[:remaining]...)
 if remaining<len(data){b.truncated=true;b.cancel()}
 return len(data),nil
}
func(b *diagnosticBuffer)result()(string,bool){b.mu.Lock();defer b.mu.Unlock();return string(b.data),b.truncated}

// Each job owns its transport: cancellation never closes an interactive pooled session.
func runDiagnostic(parent context.Context,cfg Config,auth AuthMethod,pinnedFingerprint,command string)(string,error){
 ctx,cancel:=context.WithCancel(parent);defer cancel()
 connection,err:=(&net.Dialer{}).DialContext(ctx,"tcp",cfg.Addr())
 if err!=nil{return "",errors.New("diagnostic connection failed")}
 defer connection.Close()
 if deadline,ok:=ctx.Deadline();ok{_ = connection.SetDeadline(deadline)}
 stop:=context.AfterFunc(ctx,func(){_ = connection.Close()});defer stop()
 sshConfig:=&ssh.ClientConfig{User:cfg.Username,Auth:[]ssh.AuthMethod{auth.SSHAuthMethod()},HostKeyCallback:func(_ string,_ net.Addr,key ssh.PublicKey)error{
  if ssh.FingerprintSHA256(key)!=pinnedFingerprint{return fmt.Errorf("diagnostic host key mismatch")};return nil
 }}
 transport,channels,requests,err:=ssh.NewClientConn(connection,cfg.Addr(),sshConfig)
 if err!=nil{return "",errors.New("diagnostic authentication or host identity failed")}
 client:=ssh.NewClient(transport,channels,requests);defer client.Close()
 session,err:=client.NewSession();if err!=nil{return "",errors.New("diagnostic session unavailable")};defer session.Close()
 if ctx.Err()!=nil{return "",ctx.Err()}
 output:=&diagnosticBuffer{limit:32768,cancel:cancel}
 session.Stdout=output;session.Stderr=output
 err=session.Run(command)
 text,truncated:=output.result()
 if truncated{return text,errors.New("diagnostic output limit")}
 if err!=nil{return text,errors.New("diagnostic failed or cancelled")}
 return text,nil
}
