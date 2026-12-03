package terminal

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestMonitorSessionClosesSilentTerminal(t *testing.T) {
	for _, reason := range []string{"expired", "revoked", "database unavailable"} {
		t.Run(reason, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			ticks := make(chan time.Time)
			checked := make(chan struct{})
			closed := make(chan struct{})
			stopped := make(chan struct{})
			checks := 0
			go func() {
				defer close(stopped)
				monitorSession(ctx, ticks, func(context.Context) error {
					checks++
					if checks == 1 {
						close(checked)
						return nil
					}
					return errors.New(reason)
				}, func() { close(closed) })
			}()
			ticks <- time.Unix(599, 0)
			<-checked
			select {
			case <-closed:
				t.Fatal("valid session was closed")
			default:
			}
			ticks <- time.Unix(600, 0)
			select {
			case <-closed:
			case <-time.After(time.Second):
				t.Fatal("silent terminal remained open after invalidation")
			}
			select {
			case <-stopped:
			case <-time.After(time.Second):
				t.Fatal("monitor leaked after invalidation")
			}
		})
	}
}

func TestMonitorSessionStopsOnExit(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	closed := make(chan struct{})
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		monitorSession(ctx, make(chan time.Time), func(context.Context) error {
			t.Error("unexpected validation without a tick")
			return nil
		}, func() { close(closed) })
	}()
	cancel()
	select {
	case <-stopped:
	case <-time.After(time.Second):
		t.Fatal("monitor leaked on handler exit")
	}
	select {
	case <-closed:
	default:
		t.Fatal("handler exit did not close resources")
	}
}

func TestRequestSessionGuardDistinguishesLegacyAndCancellation(t *testing.T) {
	bound, err := checkRequestSession(context.Background())
	if bound || err != nil {
		t.Fatalf("legacy request treated as authenticated session: bound=%v err=%v", bound, err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := checkRequestSession(ctx); !errors.Is(err, context.Canceled) {
		t.Fatal("cancelled lifecycle allowed dispatch")
	}
}
