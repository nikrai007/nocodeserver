package sshx

import (
	"context"
	"errors"
	"testing"

	"golang.org/x/crypto/ssh"
)

func TestPoolRechecksCachedAuthorization(t *testing.T) {
	denied := errors.New("not owned")
	allowed := true
	loads := 0
	pool := NewAuthorizedPool(func(string) (Config, AuthMethod, error) { loads++; return Config{}, nil, nil }, func(string) error {
		if !allowed {
			return denied
		}
		return nil
	})
	manager, err := pool.Manager("server")
	if err != nil {
		t.Fatal(err)
	}
	if again, err := pool.Manager("server"); err != nil || again != manager || loads != 1 {
		t.Fatal("valid cache not reused")
	}
	allowed = false
	if _, err := pool.Manager("server"); !errors.Is(err, denied) {
		t.Fatal("cached manager bypassed owner")
	}
	if _, err := pool.Ensure("server"); !errors.Is(err, denied) {
		t.Fatal("foreign connection allowed")
	}
	if _, err := pool.Run("server", "never dispatch"); !errors.Is(err, denied) {
		t.Fatal("foreign command allowed")
	}
	if _, err := pool.Stream(context.Background(), "server", "never dispatch", nil); !errors.Is(err, denied) {
		t.Fatal("foreign stream allowed")
	}
	if _, err := pool.Test("server"); !errors.Is(err, denied) {
		t.Fatal("foreign test dial allowed")
	}
	if err := pool.Disconnect("server"); !errors.Is(err, denied) {
		t.Fatal("foreign disconnect allowed")
	}
	if pool.IsConnected("server") {
		t.Fatal("foreign status leaked")
	}
	if status, _ := pool.Status("server"); status != StatusOffline {
		t.Fatal("foreign status leaked")
	}
	pool.Forget("server")
	if loads != 1 || len(pool.sessions) != 0 {
		t.Fatal("denial reloaded credentials or retained cache")
	}
}

func TestDiagnosticRunnerRechecksAuthorization(t *testing.T) {
	allowed := true
	denied := errors.New("not owned")
	pool := NewAuthorizedPool(func(string) (Config, AuthMethod, error) {
		t.Fatal("unexpected credential load")
		return Config{}, nil, nil
	}, func(string) error {
		if !allowed {
			return denied
		}
		return nil
	})
	// No transport is used: the runner must reject before attempting a dial.
	client := &ssh.Client{}
	manager := NewManager(Config{}, nil)
	manager.client = client
	manager.status = StatusOnline
	pool.sessions["server"] = manager
	_, run, err := pool.DiagnosticSession("server", "SHA256:test")
	if err != nil {
		t.Fatal(err)
	}
	// Clear the test-only fake client before authorization cleanup closes it.
	manager.client = nil
	allowed = false
	if _, err := run(context.Background(), "never dispatch"); !errors.Is(err, denied) {
		t.Fatal("captured runner bypassed owner")
	}
	if _, _, err := pool.DiagnosticSession("server", "SHA256:test"); !errors.Is(err, denied) {
		t.Fatal("foreign diagnostic captured")
	}
}

func TestClosedPoolCannotReconnectThroughRetainedManager(t *testing.T) {
	p:=NewPool(func(string)(Config,AuthMethod,error){return Config{},nil,nil})
	m,err:=p.Manager("server");if err!=nil {t.Fatal(err)}
	p.Close();p.Close()
	if _,err:=m.Ensure();err==nil {t.Fatal("retained manager reopened closed pool")}
	if _,err:=p.Manager("server");err==nil {t.Fatal("closed pool created manager")}
}
