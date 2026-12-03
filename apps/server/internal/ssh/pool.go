package sshx

import (
	"context"
	"fmt"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"
)

type Loader func(id string) (Config, AuthMethod, error)

type Pool struct {
	load      Loader
	authorize func(string) error

	mu       sync.Mutex
	sessions map[string]*Manager
	closed bool
}

// NewAuthorizedPool binds access checks to this pool's immutable owner scope.
func NewAuthorizedPool(load Loader, authorize func(string) error) *Pool {
	p := NewPool(load)
	if authorize == nil {
		authorize = func(string) error { return fmt.Errorf("server authorization unavailable") }
	}
	p.authorize = authorize
	return p
}

// CheckAccess also discards this pool's stale cached connection on denial.
func (p *Pool) CheckAccess(id string) error {
	if err:=p.checkScope(id);err!=nil {p.forget(id);return err}
	return nil
}

// checkScope never mutates managers and is safe for a manager to call.
func (p *Pool) checkScope(id string) error {
	p.mu.Lock();closed:=p.closed;p.mu.Unlock()
	if closed {return fmt.Errorf("ssh pool is closed")}
	if p.authorize != nil {return p.authorize(id)}
	return nil
}

func NewPool(load Loader) *Pool {
	return &Pool{
		load:     load,
		sessions: map[string]*Manager{},
	}
}

func (p *Pool) Ensure(id string) (*ssh.Client, error) {
	mgr, err := p.Manager(id)
	if err != nil {
		return nil, err
	}
	return mgr.Ensure()
}

func (p *Pool) Run(id, command string) ([]byte, error) {
	mgr, err := p.Manager(id)
	if err != nil {
		return nil, err
	}
	return mgr.Run(command)
}

func (p *Pool) Stream(ctx context.Context, id, command string, onLine func(string)) ([]byte, error) {
	mgr, err := p.Manager(id)
	if err != nil {
		return nil, err
	}
	return mgr.Stream(ctx, command, onLine)
}

func (p *Pool) Manager(id string) (*Manager, error) {
	if id == "" {
		return nil, fmt.Errorf("server id is required")
	}
	if err := p.CheckAccess(id); err != nil {
		return nil, err
	}
	p.mu.Lock()
	if mgr, ok := p.sessions[id]; ok {
		p.mu.Unlock()
		return mgr, nil
	}
	p.mu.Unlock()

	cfg, auth, err := p.load(id)
	if err != nil {
		return nil, err
	}
	if err := p.CheckAccess(id); err != nil {
		return nil, err
	}
	mgr := NewManager(cfg, auth)
	mgr.id = id
	mgr.authorize = p.checkScope

	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {return nil,fmt.Errorf("ssh pool is closed")}
	if existing, ok := p.sessions[id]; ok {
		return existing, nil
	}
	p.sessions[id] = mgr
	return mgr, nil
}

func (p *Pool) IsConnected(id string) bool {
	if p.CheckAccess(id) != nil {
		return false
	}
	p.mu.Lock()
	mgr, ok := p.sessions[id]
	p.mu.Unlock()
	if !ok {
		return false
	}
	status, _ := mgr.Status()
	return status == StatusOnline
}

func (p *Pool) Status(id string) (Status, string) {
	if p.CheckAccess(id) != nil {
		return StatusOffline, ""
	}
	p.mu.Lock()
	mgr, ok := p.sessions[id]
	p.mu.Unlock()
	if !ok {
		return StatusOffline, ""
	}
	return mgr.Status()
}

func (p *Pool) Disconnect(id string) error {
	if err := p.CheckAccess(id); err != nil {
		return err
	}
	p.mu.Lock()
	mgr, ok := p.sessions[id]
	if ok {
		delete(p.sessions, id)
	}
	p.mu.Unlock()
	if !ok {
		return nil
	}
	return mgr.Close()
}

func (p *Pool) DisconnectAll() {
	p.mu.Lock()
	sessions := p.sessions
	p.sessions = map[string]*Manager{}
	p.mu.Unlock()
	for _, mgr := range sessions {
		_ = mgr.Close()
	}
}

// Close permanently shuts down a scoped runtime; background cleanup cannot
// recreate transports after its owner runtime has been disposed.
func (p *Pool) Close() {
	p.mu.Lock();p.closed=true;p.mu.Unlock()
	p.DisconnectAll()
}

func (p *Pool) Test(id string) (time.Duration, error) {
	if err := p.CheckAccess(id); err != nil {
		return 0, err
	}
	cfg, auth, err := p.load(id)
	if err != nil {
		return 0, err
	}
	start := time.Now()
	client, err := Dial(cfg, auth)
	latency := time.Since(start)
	if err != nil {
		return latency, err
	}
	_ = client.Close()
	return latency, nil
}

func (p *Pool) Forget(id string) {
	if p.CheckAccess(id) != nil {
		return
	}
	p.forget(id)
}

func (p *Pool) forget(id string) {
	p.mu.Lock()
	mgr, ok := p.sessions[id]
	if ok {
		delete(p.sessions, id)
	}
	p.mu.Unlock()
	if ok {
		_ = mgr.Close()
	}
}
