// Package taskmanager supervises named tasks that are started and stopped while
// the program runs, such as one worker per tenant.
//
// Create a [Manager] with [NewManager], add tasks with StartTask, and end them
// with StopTask or StopAll. Tasks implement task.Task from
// github.com/go-sphere/sphere/core/task. It is not a process runner: servers and
// one-shot jobs that live as long as the process belong in boot.NewApplication.
//
// # Usage
//
//	m := taskmanager.NewManager()
//	if err := m.StartTask(ctx, "tenant-42", worker); err != nil {
//		return err // ErrTaskAlreadyExists while "tenant-42" is running
//	}
//	defer func() { _ = m.StopAll(ctx) }()
package taskmanager
