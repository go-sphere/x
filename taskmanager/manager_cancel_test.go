package taskmanager

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"testing/synctest"
	"time"

	"github.com/go-sphere/sphere/core/task"
)

// Start's ctx is live while Stop drains, and is cancelled when Stop returns or
// overruns its budget.
func TestStartContextOutlivesStop(t *testing.T) {
	for _, tt := range []struct {
		name        string
		drain, want time.Duration
	}{
		{"in time", 3 * time.Second, 3 * time.Second},
		{"overrun", 8 * time.Second, 5 * time.Second},
	} {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				var cancelled time.Duration
				begin := time.Now()
				m := NewManager(WithManagerCleanupTimeout(5 * time.Second))
				if err := m.StartTask(t.Context(), "w", task.NewFunc("w", func(ctx context.Context) error {
					<-ctx.Done()
					cancelled = time.Since(begin)
					return ctx.Err()
				}, func(context.Context) error {
					time.Sleep(tt.drain)
					return nil
				})); err != nil {
					t.Fatalf("StartTask: %v", err)
				}
				synctest.Wait()
				if err := m.StopTask(t.Context(), "w"); err != nil {
					t.Errorf("StopTask: %v", err)
				}
				if cancelled != tt.want {
					t.Errorf("Start's ctx was cancelled after %v, want %v", cancelled, tt.want)
				}
			})
		})
	}
}

// A Canceled error only counts as a clean end when the task was told to stop.
func TestCanceledWhileRunningIsAFailure(t *testing.T) {
	upstream := fmt.Errorf("upstream: %w", context.Canceled)

	m := NewManager()
	if err := m.StartTask(t.Context(), "client", newScriptTask("client", func(context.Context) error { return upstream }, nil)); err != nil {
		t.Fatalf("StartTask: %v", err)
	}
	if err := m.Wait(); !errors.Is(err, upstream) {
		t.Errorf("Wait = %v, want %v", err, upstream)
	}

	m = NewManager()
	closed := make(chan struct{})
	if err := m.StartTask(t.Context(), "client", newScriptTask("client",
		func(context.Context) error { <-closed; return upstream },
		func(context.Context) error { close(closed); return nil },
	)); err != nil {
		t.Fatalf("StartTask: %v", err)
	}
	if err := m.StopTask(t.Context(), "client"); err != nil {
		t.Errorf("StopTask = %v, want nil", err)
	}
}
