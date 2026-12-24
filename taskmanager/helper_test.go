package taskmanager

import (
	"context"
	"testing"
	"time"

	"github.com/go-sphere/sphere/core/task/tasktest"
)

// newScriptTask returns a fake that runs the given callbacks. With a nil onStart
// its Start blocks until it is stopped.
func newScriptTask(id string, onStart, onStop func(context.Context) error) *tasktest.Fake {
	f := tasktest.NewFake(id)
	f.StartFunc = onStart
	f.StopFunc = onStop
	return f
}

func waitError(t *testing.T, ch <-chan error, desc string) error {
	t.Helper()
	select {
	case err := <-ch:
		return err
	case <-time.After(2 * time.Second):
		t.Fatalf("timeout waiting for %s", desc)
		return nil
	}
}
