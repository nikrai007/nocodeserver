package sshx

import (
 "context"
 "strings"
 "testing"
)
func TestDiagnosticBufferBound(t *testing.T){
 ctx,cancel:=context.WithCancel(context.Background());defer cancel()
 buffer:=&diagnosticBuffer{limit:10,cancel:cancel}
 n,err:=buffer.Write([]byte(strings.Repeat("x",100)))
 output,truncated:=buffer.result()
 if n!=100||err!=nil||len(output)!=10||!truncated||ctx.Err()==nil{t.Fatal("unbounded output")}
}
func TestDiagnosticCaptureCannotReconnectOrOmitTrust(t *testing.T){
 pool:=NewPool(func(string)(Config,AuthMethod,error){t.Fatal("capture loaded credentials/reconnected");return Config{},nil,nil})
 if _,_,err:=pool.DiagnosticSession("s1","");err==nil{t.Fatal("host pin missing")}
 if _,_,err:=pool.DiagnosticSession("s1","SHA256:test");err==nil{t.Fatal("disconnected target accepted")}
}
