package auth

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func TestLongHTTPStopsOnInvalidSession(t *testing.T) {
	for _, reason := range []string{"revoke", "idle", "absolute", "database-error"} {
		t.Run(reason, func(t *testing.T) {
			db := sessionDB(t, false)
			var clock atomic.Int64
			clock.Store(100000)
			store, err := NewStore(db, time.Hour, func() time.Time { return time.Unix(clock.Load(), 0) })
			if err != nil {
				t.Fatal(err)
			}
			h, err := NewHTTP(store, "https://ncs.example")
			if err != nil {
				t.Fatal(err)
			}
			token, err := store.Issue(context.Background(), "owner")
			if err != nil {
				t.Fatal(err)
			}
			finished := make(chan error, 1)
			target := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				// Nested middleware must reuse the outer cancellation writer/watcher.
				guard, ok := w.(*sessionResponse)
				if !ok {
					finished <- errors.New("missing write guard")
					return
				}
				if _, nested := guard.ResponseWriter.(*sessionResponse); nested {
					finished <- errors.New("duplicate write guard")
					return
				}
				_, _ = io.WriteString(w, "started\n")
				w.(http.Flusher).Flush()
				<-r.Context().Done()
				_, err := io.WriteString(w, "private-late-output")
				finished <- err
			})
			server := httptest.NewServer(h.Middleware(h.Middleware(target)))
			defer server.Close()
			req, _ := http.NewRequest("GET", server.URL, nil)
			req.AddCookie(&http.Cookie{Name: SessionCookieName, Value: token})
			client := &http.Client{Timeout: 5 * time.Second}
			response, err := client.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer response.Body.Close()
			reader := bufio.NewReader(response.Body)
			if line, err := reader.ReadString('\n'); err != nil || line != "started\n" {
				t.Fatalf("stream start: %q %v", line, err)
			}
			switch reason {
			case "revoke":
				if err := store.Revoke(context.Background(), token); err != nil {
					t.Fatal(err)
				}
			case "idle":
				clock.Add(600)
			case "absolute":
				clock.Add(3600)
			case "database-error":
				if err := db.Close(); err != nil {
					t.Fatal(err)
				}
			}
			select {
			case err := <-finished:
				if !errors.Is(err, context.Canceled) {
					t.Fatalf("late write was not blocked: %v", err)
				}
			case <-time.After(4 * time.Second):
				t.Fatal("long request survived invalid session")
			}
			remaining, _ := io.ReadAll(reader)
			if strings.Contains(string(remaining), "private-late-output") {
				t.Fatal("private output escaped after invalidation")
			}
		})
	}
}

func TestSessionWriterPreservesWebSocketHijack(t *testing.T) {
	db := sessionDB(t, false)
	store, err := NewStore(db, time.Hour, nil)
	if err != nil {
		t.Fatal(err)
	}
	h, err := NewHTTP(store, "https://ncs.example")
	if err != nil {
		t.Fatal(err)
	}
	token, err := store.Issue(context.Background(), "owner")
	if err != nil {
		t.Fatal(err)
	}
	upgrader := websocket.Upgrader{CheckOrigin: func(r *http.Request) bool { return r.Header.Get("Origin") == "https://ncs.example" }}
	server := httptest.NewServer(h.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()
		kind, payload, err := conn.ReadMessage()
		if err == nil {
			_ = conn.WriteMessage(kind, payload)
		}
	})))
	defer server.Close()
	headers := http.Header{"Origin": []string{"https://ncs.example"}, "Cookie": []string{fmt.Sprintf("%s=%s", SessionCookieName, token)}}
	conn, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(server.URL, "http"), headers)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_ = conn.SetReadDeadline(time.Now().Add(time.Second))
	if err := conn.WriteMessage(websocket.TextMessage, []byte("hello")); err != nil {
		t.Fatal(err)
	}
	_, payload, err := conn.ReadMessage()
	if err != nil || string(payload) != "hello" {
		t.Fatalf("websocket wrapper failed: %q %v", payload, err)
	}
}

func TestShortHTTPDoesNotRenewAndCancelsItsWatcher(t *testing.T) {
	db := sessionDB(t, false)
	now := time.Unix(100000, 0)
	store, err := NewStore(db, time.Hour, func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	h, err := NewHTTP(store, "https://ncs.example")
	if err != nil {
		t.Fatal(err)
	}
	token, err := store.Issue(context.Background(), "owner")
	if err != nil {
		t.Fatal(err)
	}
	var requestContext context.Context
	r := httptest.NewRequest("GET", "https://ncs.example/test", nil)
	r.AddCookie(&http.Cookie{Name: SessionCookieName, Value: token})
	h.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { requestContext = r.Context(); w.WriteHeader(204) })).ServeHTTP(httptest.NewRecorder(), r)
	if requestContext.Err() != context.Canceled {
		t.Fatal("short request retained watcher context")
	}
	session, err := store.Read(context.Background(), token)
	if err != nil || session.LastActivityAt != now.Unix() {
		t.Fatal("read renewed session", err)
	}
}
