package servers

import (
	"context"
	"errors"
	"net"
	"testing"

	"golang.org/x/crypto/ssh"
	sshx "nocodeserver/server/internal/ssh"
)

func TestServicePropagatesHostTrustToEveryDialPath(t *testing.T) {
	legacy := testService(t)
	denied := errors.New("untrusted host key")
	callback := func(string, net.Addr, ssh.PublicKey) error { return denied }
	policy,err:=sshx.NewTargetPolicy("10.0.0.0/8","10.99.0.0/16","2222");if err!=nil{t.Fatal(err)}
	svc := NewServiceWithSSHPolicy(legacy.store, legacy.box, callback, policy)
	checks := 0
	svc.SetDialer(func(cfg sshx.Config, _ sshx.AuthMethod) error {
		checks++
		if cfg.TargetPolicy != policy {t.Fatal("dial lost immutable target policy")}
		if cfg.HostKeyCallback == nil || !errors.Is(cfg.HostKeyCallback("", nil, nil), denied) {
			t.Fatal("dial lost immutable host trust")
		}
		return nil
	})
	ctx := context.Background()
	input := Input{Name: "test", Host: "example.invalid", Port: 2222, Username: "operator", AuthType: AuthPassword, Password: "test-secret"}
	created, err := svc.Create(ctx, input)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Test(ctx, created.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.TestDraft(ctx, "", input); err != nil {
		t.Fatal(err)
	}
	input.Password = ""
	if _, err := svc.TestDraft(ctx, created.ID, input); err != nil {
		t.Fatal(err)
	}
	input.Host="replacement.example.invalid"
	if _,err:=svc.Update(ctx,created.ID,input);err!=nil{t.Fatal(err)}
	cfg, _, err := svc.loadAuth(created.ID)
	if err != nil || cfg.TargetPolicy != policy || cfg.HostKeyCallback == nil || !errors.Is(cfg.HostKeyCallback("", nil, nil), denied) {
		t.Fatal("pooled auth loader lost trust callback")
	}
	if checks != 5 {
		t.Fatalf("dial paths tested=%d", checks)
	}
	if legacy.hostKeyCallback != nil || legacy.targetPolicy != nil {
		t.Fatal("legacy service trust changed")
	}
}
