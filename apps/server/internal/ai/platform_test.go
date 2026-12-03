package ai

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

func platformFixture(t *testing.T, postgres bool) (*PlatformStore, *Store, PlatformConfig) {
	t.Helper()
	t.Setenv("NOCODE_AI_ALLOWED_HOSTS", "provider.example")
	legacy := ownedAITestStore(t, postgres)
	for _, query := range []string{
		`INSERT INTO users(id,kind,created_at) VALUES('admin','hosted',1),('a','hosted',1),('b','hosted',1)`,
		`INSERT INTO user_roles(user_id,role,created_at) VALUES('admin','platform_admin',1)`,
	} {
		if _, err := legacy.db.Exec(query); err != nil {
			t.Fatal(err)
		}
	}
	p, err := NewPlatformStore(legacy.db, legacy.cipher)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	initial, err := p.GetConfig(ctx, "admin")
	if err != nil || initial.Enabled || initial.Configured {
		t.Fatal("platform enabled without operator config", err)
	}
	c, err := p.PutConfig(ctx, "admin", PlatformConfigUpdate{Enabled: true, Endpoint: "https://provider.example/v1/chat/completions", Model: "operator-model", APIKey: "private-platform-key"})
	if err != nil {
		t.Fatal(err)
	}
	owned, err := NewOwnedStore(legacy.db, legacy.cipher, "a")
	if err != nil {
		t.Fatal(err)
	}
	return p, owned, c
}

func TestPlatformDurableAdmissionAndIsolation(t *testing.T) {
	for _, postgres := range []bool{false, true} {
		t.Run(fmt.Sprintf("postgres=%t", postgres), func(t *testing.T) {
			p, owned, c := platformFixture(t, postgres)
			ctx := context.Background()
			if _, err := p.GetConfig(ctx, "a"); !errors.Is(err, ErrPlatformForbidden) {
				t.Fatal("user read admin configuration", err)
			}
			if _, err := p.PutGrant(ctx, "a", "a", PlatformGrantUpdate{Eligible: true, RequestLimit: 5}); !errors.Is(err, ErrPlatformForbidden) {
				t.Fatal("user granted own quota", err)
			}
			g, err := p.PutGrant(ctx, "admin", "a", PlatformGrantUpdate{Eligible: true, RequestLimit: 1})
			if err != nil {
				t.Fatal(err)
			}
			if _, _, err := p.load(ctx, "b"); !errors.Is(err, ErrPlatformUnavailable) {
				t.Fatal("unlisted user loaded platform", err)
			}
			if _, err := p.PutGrant(ctx, "admin", "a", PlatformGrantUpdate{Eligible: true, RequestLimit: 9}); !errors.Is(err, ErrPlatformConflict) {
				t.Fatal("stale grant accepted", err)
			}
			var wg sync.WaitGroup
			results := make(chan error, 8)
			for i := 0; i < 8; i++ {
				wg.Add(1)
				go func() { defer wg.Done(); results <- p.reserve(ctx, "a", c.Revision) }()
			}
			wg.Wait()
			close(results)
			wins := 0
			for err := range results {
				if err == nil {
					wins++
				} else if !errors.Is(err, ErrPlatformQuota) {
					t.Fatal(err)
				}
			}
			if wins != 1 {
				t.Fatalf("admitted %d requests for one credit", wins)
			}
			fresh, err := NewPlatformStore(owned.db, owned.cipher)
			if err != nil {
				t.Fatal(err)
			}
			if err := fresh.reserve(ctx, "a", c.Revision); !errors.Is(err, ErrPlatformQuota) {
				t.Fatal("restart reset usage", err)
			}
			if _, err := p.PutGrant(ctx, "admin", "a", PlatformGrantUpdate{Revision: g.Revision, Eligible: true, RequestLimit: 0}); !errors.Is(err, ErrPlatformInvalid) {
				t.Fatal("usage reset permitted", err)
			}
			g, err = p.PutGrant(ctx, "admin", "a", PlatformGrantUpdate{Revision: g.Revision, Eligible: true, RequestLimit: 3})
			if err != nil || g.RequestsUsed != 1 {
				t.Fatal("explicit replenishment reset usage", err)
			}
			changed, err := p.PutConfig(ctx, "admin", PlatformConfigUpdate{Revision: c.Revision, Enabled: true, Endpoint: c.Endpoint, Model: "new-model"})
			if err != nil {
				t.Fatal(err)
			}
			if err := p.reserve(ctx, "a", c.Revision); !errors.Is(err, ErrPlatformQuota) {
				t.Fatal("stale loaded credentials admitted", err)
			}
			_, key, err := p.load(ctx, "a")
			if err != nil || key != "private-platform-key" {
				t.Fatal("key preservation failed", err)
			}
			personal, _, err := owned.Load(ctx)
			if err != nil || personal.Configured {
				t.Fatal("platform leaked into personal default", err)
			}
			if _, _, err := owned.LoadProfile(ctx, "platform"); err == nil {
				t.Fatal("personal profile resolved platform")
			}
			if _, err := p.PutGrant(ctx, "admin", "a", PlatformGrantUpdate{Revision: g.Revision, Eligible: false, RequestLimit: 3}); err != nil {
				t.Fatal(err)
			}
			if err := p.reserve(ctx, "a", changed.Revision); !errors.Is(err, ErrPlatformQuota) {
				t.Fatal("revoked grant admitted", err)
			}
			current, err := p.GetGrant(ctx, "admin", "a")
			if err != nil {
				t.Fatal(err)
			}
			if _, err := p.PutGrant(ctx, "admin", "a", PlatformGrantUpdate{Revision: current.Revision, Eligible: true, RequestLimit: 3}); err != nil {
				t.Fatal(err)
			}
			if _, err := owned.db.Exec(`UPDATE users SET disabled_at=1 WHERE id='a'`); err != nil {
				t.Fatal(err)
			}
			if err := p.reserve(ctx, "a", changed.Revision); !errors.Is(err, ErrPlatformQuota) {
				t.Fatal("disabled user admitted", err)
			}
			var encrypted string
			if err := owned.db.QueryRow(`SELECT encrypted_key FROM ai_platform_config`).Scan(&encrypted); err != nil || strings.Contains(encrypted, "private-platform-key") {
				t.Fatal("plaintext key stored", err)
			}
			raw, _ := json.Marshal(changed)
			if strings.Contains(string(raw), "private-platform-key") {
				t.Fatal("key in safe DTO")
			}
			var leaks int
			if err := owned.db.QueryRow(`SELECT COUNT(*) FROM admin_audit WHERE summary LIKE '%private-platform-key%'`).Scan(&leaks); err != nil || leaks != 0 {
				t.Fatal("key in audit", err)
			}
			if _, err := owned.db.Exec(`DELETE FROM user_roles WHERE user_id='admin'`); err != nil {
				t.Fatal(err)
			}
			if _, err := p.PutConfig(ctx, "admin", PlatformConfigUpdate{Revision: changed.Revision, Endpoint: changed.Endpoint, Model: changed.Model}); !errors.Is(err, ErrPlatformForbidden) {
				t.Fatal("revoked administrator changed config", err)
			}
		})
	}
}

type platformFailingProvider struct{ calls int }

func (p *platformFailingProvider) Stream(context.Context, Config, string, []Message, func(string) error) error {
	p.calls++
	return errors.New("private upstream failure")
}

func TestPlatformHTTPChargesTestAndChatAndRejectsOtherPaths(t *testing.T) {
	for _, path := range []string{"/api/ai/test", "/api/ai/chat"} {
		t.Run(path, func(t *testing.T) {
			p, owned, c := platformFixture(t, false)
			ctx := context.Background()
			if _, err := p.PutGrant(ctx, "admin", "a", PlatformGrantUpdate{Eligible: true, RequestLimit: 1}); err != nil {
				t.Fatal(err)
			}
			provider := &platformFailingProvider{}
			h := NewHandler(owned, provider, func() bool { return true }).WithPlatform(p)
			body := fmt.Sprintf(`{"profileId":"platform","configRevision":%q}`, c.Revision)
			if path == "/api/ai/chat" {
				body = fmt.Sprintf(`{"mode":"assist","messages":[{"role":"user","content":"hello"}],"profileId":"platform","configRevision":%q}`, c.Revision)
			}
			request := func(path, body string) *httptest.ResponseRecorder {
				r := httptest.NewRequest("POST", path, strings.NewReader(body))
				r.Header.Set("Content-Type", "application/json")
				w := httptest.NewRecorder()
				h.ServeHTTP(w, r)
				return w
			}
			first := request(path, body)
			if provider.calls != 1 || strings.Contains(first.Body.String(), "private upstream") {
				t.Fatalf("dispatch/redaction: %d %s", provider.calls, first.Body.String())
			}
			second := request(path, body)
			if second.Code != 429 || provider.calls != 1 {
				t.Fatal("failed dispatch refunded or exhaustion sent SSE headers", second.Code)
			}
			for _, blocked := range []struct{ path, body string }{
				{"/api/ai/models", `{"profileId":"platform","endpoint":"https://provider.example/v1","apiKey":"supplied"}`},
				{"/api/ai/widgets/draft", `{"profileId":"platform","prompt":"draft"}`},
				{"/api/ai/execution/plans", `{"profileId":"platform","objective":"inspect"}`},
			} {
				w := request(blocked.path, blocked.body)
				if w.Code < 400 || provider.calls != 1 {
					t.Fatal("excluded path dispatched", blocked.path, w.Code)
				}
			}
		})
	}
}

func TestPlatformAuditFailureRollsBackConfig(t *testing.T) {
	p, owned, c := platformFixture(t, false)
	ctx := context.Background()
	if _, err := owned.db.Exec(`CREATE TRIGGER reject_platform_audit BEFORE INSERT ON admin_audit BEGIN SELECT RAISE(ABORT,'audit unavailable'); END`); err != nil {
		t.Fatal(err)
	}
	if _, err := p.PutConfig(ctx, "admin", PlatformConfigUpdate{Revision: c.Revision, Enabled: false, Endpoint: c.Endpoint, Model: c.Model}); err == nil {
		t.Fatal("audit failure committed")
	}
	fresh, err := p.GetConfig(ctx, "admin")
	if err != nil || fresh.Revision != c.Revision || !fresh.Enabled {
		t.Fatal("failed write changed configuration", err)
	}
	if _, err := p.PutGrant(ctx, "admin", "a", PlatformGrantUpdate{Eligible: true, RequestLimit: 1}); err == nil {
		t.Fatal("grant committed without audit")
	}
	grant, err := p.GetGrant(ctx, "admin", "a")
	if err != nil || grant.Revision != "" {
		t.Fatal("failed grant persisted", err)
	}
	if err := owned.db.Close(); err != nil {
		t.Fatal(err)
	}
	if err := p.reserve(ctx, "a", c.Revision); err == nil {
		t.Fatal("database failure admitted request")
	}
}

func TestPlatformPolicyRemovalStillAllowsDisable(t *testing.T) {
	p, _, c := platformFixture(t, false)
	ctx := context.Background()
	t.Setenv("NOCODE_AI_ALLOWED_HOSTS", "")
	if _, _, err := p.load(ctx, "a"); !errors.Is(err, ErrPlatformUnavailable) {
		t.Fatal("platform used implicit host policy", err)
	}
	if _, err := p.PutConfig(ctx, "admin", PlatformConfigUpdate{Revision: c.Revision, Enabled: true, Endpoint: c.Endpoint, Model: c.Model}); !errors.Is(err, ErrPlatformInvalid) {
		t.Fatal("enabled without explicit host policy", err)
	}
	if _, err := p.PutConfig(ctx, "admin", PlatformConfigUpdate{Revision: c.Revision, Enabled: false, Endpoint: c.Endpoint, Model: c.Model}); err != nil {
		t.Fatal("operator could not disable after policy removal", err)
	}
}
