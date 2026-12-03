package filesystem

import (
	"context"
	"errors"
	"testing"
)

func TestMutationsRejectCancelledContextBeforeConnecting(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	// A nil pool makes any attempted transport access fail this test immediately.
	service := New(nil)
	operations := map[string]func() error{
		"list":    func() error { _, err := service.ListContext(ctx, "server", "/"); return err },
		"home":    func() error { _, err := service.HomeContext(ctx, "server"); return err },
		"preview": func() error { _, err := service.PreviewContext(ctx, "server", "/file"); return err },
		"create":  func() error { return service.CreateContext(ctx, "server", "/file") },
		"mkdir":   func() error { return service.MkdirContext(ctx, "server", "/directory") },
		"rename":  func() error { return service.RenameContext(ctx, "server", "/from", "/to") },
		"delete":  func() error { return service.DeleteContext(ctx, "server", "/file") },
	}
	for name, operation := range operations {
		t.Run(name, func(t *testing.T) {
			if err := operation(); !errors.Is(err, context.Canceled) {
				t.Fatalf("cancelled mutation returned %v", err)
			}
		})
	}
}
