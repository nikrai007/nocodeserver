package filesystem

import (
	"context"
	"errors"
	"testing"
	sshx "nocodeserver/server/internal/ssh"
)

func TestTransferRequiresBothServers(t *testing.T) {
	svc := New(nil)
	err := svc.Transfer(context.Background(), "", "other", "/tmp/a", "/tmp", "", false, false)
	if err == nil {
		t.Fatal("expected an error when the source server is missing")
	}
	err = svc.Transfer(context.Background(), "a", "a", "/tmp/a", "/tmp", "", false, false)
	if err == nil {
		t.Fatal("expected an error when both servers are the same")
	}
}

func TestTransferAuthorizesBothBeforeOpeningEither(t *testing.T) {
	denied:=errors.New("not owned")
	pool:=sshx.NewAuthorizedPool(func(string)(sshx.Config,sshx.AuthMethod,error){t.Fatal("opened source before authorizing destination");return sshx.Config{},nil,nil},func(id string)error{if id=="foreign" {return denied};return nil})
	service:=New(pool)
	for _,ids:=range [][2]string{{"owned","foreign"},{"foreign","owned"}} {
		if err:=service.Transfer(context.Background(),ids[0],ids[1],"/tmp/file","/tmp","",false,true);!errors.Is(err,denied) {t.Fatalf("foreign transfer accepted: %v",err)}
	}
}
