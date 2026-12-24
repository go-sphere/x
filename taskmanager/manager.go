package taskmanager

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/go-sphere/sphere/core/safe"
	"github.com/go-sphere/sphere/core/task"
	"github.com/go-sphere/sphere/log"
)

var (
	// ErrTaskAlreadyExists is returned by Manager.StartTask when name is already running.
	ErrTaskAlreadyExists = errors.New("task already exists")
	// ErrTaskNotFound is returned by lookup helpers when name is not running.
	// StopTask after a successful stop returns nil, not this error.
	ErrTaskNotFound = errors.New("task not found")
)

// ManagerOption customizes manager runtime behavior.
type ManagerOption func(*managerOptions)

type managerOptions struct {
	cleanupTimeout time.Duration
}

// defaultManagerCleanupTimeout bounds the ctx handed to each task's Stop when the
// caller configures nothing. A default matters here because every task is stopped
// before its entry is retired, so Wait blocks on those Stop calls — and Wait takes
// no context of its own. Without a bound, one task whose Stop honours its context
// but never completes on its own would hang Wait for the life of the process.
const defaultManagerCleanupTimeout = 30 * time.Second

// WithManagerCleanupTimeout configures the timeout applied to the ctx passed to
// each task's Stop() inside the manager's internal cleanup goroutine. It is
// independent of the caller's wait context — callers pass their own ctx to
// StopTask/StopAll for hard caller-side timeouts. A non-positive duration disables
// the timeout and uses context.Background(); pass 0 to opt out of the
// defaultManagerCleanupTimeout that NewManager otherwise applies.
//
// The timeout only bounds the context a task's Stop receives. A Stop that ignores
// its context still runs as long as it likes, but Start's ctx is cancelled then.
func WithManagerCleanupTimeout(timeout time.Duration) ManagerOption {
	return func(o *managerOptions) {
		o.cleanupTimeout = timeout
	}
}

type managedTask struct {
	name   string
	task   task.Task
	cancel context.CancelFunc // cancels Start's ctx

	stopping atomic.Bool // set before the task's Stop is called

	doneCh     chan struct{}
	stopDoneCh chan struct{}
	stopOnce   sync.Once

	mu       sync.Mutex
	startErr error
	stopErr  error
}

func newManagedTask(name string, t task.Task, cancel context.CancelFunc) *managedTask {
	return &managedTask{
		name:       name,
		task:       t,
		cancel:     cancel,
		doneCh:     make(chan struct{}),
		stopDoneCh: make(chan struct{}),
	}
}

func (t *managedTask) setStartErr(err error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.startErr = err
}

func (t *managedTask) getStartErr() error {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.startErr
}

func (t *managedTask) setStopErr(err error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.stopErr = err
}

func (t *managedTask) getStopErr() error {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.stopErr
}

// Manager is a supervisor for named tasks started later at runtime.
// It is not the process runner: HTTP servers and one-shot jobs belong in an
// application driven by boot.Run. A running task may call StartTask, also
// while Wait or StopAll is in progress.
//
// Every task the manager starts is stopped exactly once,
// including one that returned from Start on its own without anyone asking it to
// shut down, so a task that allocated in Start and then exited early still gets
// to release. Its Stop runs before Start's ctx is cancelled. Task implementations must therefore tolerate Stop after Start has
// already returned, as the Task interface requires.
//
// Create a Manager with NewManager; the zero value is not usable. Its methods
// are safe for concurrent use.
type Manager struct {
	opts managerOptions

	mu sync.RWMutex
	// tasks only contains non-nil entries created by newManagedTask.
	tasks map[string]*managedTask
	// tombstones retains the final result of removed tasks so that a StopTask /
	// GetTaskResult call after a task has already exited surfaces its cached
	// result instead of ErrTaskNotFound. Entries are cleared when the same name
	// is re-registered via StartTask.
	//
	// Callers that start tasks under ever-changing names (a per-job UUID, say)
	// would otherwise grow this map without bound, so it is capped at
	// maxTombstones entries with the oldest evicted first; tombstoneOrder tracks
	// that insertion order. An evicted name falls back to ErrTaskNotFound.
	tombstones     map[string]error
	tombstoneOrder []string

	// running counts task goroutines that have not exited; idle is closed when
	// it drops to zero. Both are guarded by mu. A plain WaitGroup cannot be
	// used because StartTask may Add while Wait is blocked.
	running  int
	idle     chan struct{}
	startErr errorList
	stopErr  errorList
}

// maxTombstones bounds how many finished-task results the manager retains. It is
// far above the number of distinct names a typical manager sees, and only matters
// for callers generating a fresh name per task.
const maxTombstones = 1024

// maxRetainedErrors bounds the manager's lifetime start/stop error accumulators.
// They are never reset, so a supervisor restarting a failing task would otherwise
// grow them without limit and make every Wait/StopAll join an ever-longer list.
// The cap mirrors maxTombstones: far above what a healthy manager produces, and
// only reached by callers churning through failures.
const maxRetainedErrors = 1024

// NewManager creates a new task manager with no initial tasks.
//
// Unless WithManagerCleanupTimeout says otherwise it applies
// defaultManagerCleanupTimeout as each task's Stop budget. A Stop that
// legitimately needs longer must raise the bound, or pass 0 for an unbounded
// cleanup context.
func NewManager(options ...ManagerOption) *Manager {
	opts := managerOptions{cleanupTimeout: defaultManagerCleanupTimeout}
	for _, option := range options {
		if option == nil {
			continue
		}
		option(&opts)
	}

	manager := &Manager{
		opts:       opts,
		tasks:      make(map[string]*managedTask),
		tombstones: make(map[string]error),
	}
	manager.startErr.limit = maxRetainedErrors
	manager.stopErr.limit = maxRetainedErrors
	return manager
}

// StartTask starts a new task with the given name.
// Returns ErrTaskAlreadyExists if a task with the same name is still
// registered, which includes a run whose Stop has not settled yet.
// The task runs in its own goroutine and can be stopped individually using StopTask.
// The provided ctx becomes the parent context of this task's run context.
//
// StartTask returns once the task's goroutine is launched; it does not wait
// for Start. A nil task or empty name returns an error without starting
// anything. When Start returns on its own, the manager calls Stop and retires
// the entry; a Start failure is reported later through GetTaskResult, Wait,
// and StopAll, not by StartTask.
func (m *Manager) StartTask(ctx context.Context, name string, t task.Task) error {
	if isNilTask(t) {
		return errors.New("task is nil")
	}
	if name == "" {
		return errors.New("task name is empty")
	}
	if ctx == nil {
		ctx = context.Background()
	}

	runCtx, cancel := context.WithCancel(ctx)

	m.mu.Lock()
	// An entry stays registered until its run goroutine has stopped it, so a
	// name is free again only once the previous run has fully retired.
	if _, ok := m.tasks[name]; ok {
		m.mu.Unlock()
		cancel()
		return ErrTaskAlreadyExists
	}
	entry := newManagedTask(name, t, cancel)
	m.dropTombstone(name)
	m.tasks[name] = entry
	if m.running == 0 {
		m.idle = make(chan struct{})
	}
	m.running++
	m.mu.Unlock()

	go func() {
		defer m.taskExited()
		defer close(entry.doneCh)

		log.Infof("<manager> %s starting", name)
		err := guard(runCtx, name, t.Start)

		// A context.Canceled result is only expected when the task was told to
		// stop or the caller's parent ctx was cancelled. Otherwise the task failed
		// on its own, even if the error wraps context.Canceled (upstream HTTP/DB
		// clients routinely do), so it is recorded. A recovered panic is always a
		// failure, even panic(context.Canceled).
		provoked := errors.Is(err, context.Canceled) && !isTaskPanic(err) && (entry.stopping.Load() || runCtx.Err() != nil)
		if err != nil && !provoked {
			logTaskError(name, err)
			entry.setStartErr(err)
			m.startErr.add(err)
		}

		// Stop is the cleanup half of the lifecycle, not merely an interrupt, so it
		// runs even when the task exited on its own. Without this a task that
		// allocated in Start and exited early would never get the chance to release.
		//
		// stopOnce makes this a no-op when StopTask/StopAll already requested the
		// stop; waiting on stopDoneCh then simply joins the in-flight one. Waiting
		// before retiring the entry is what lets Wait promise that every Stop has
		// settled, and it guarantees the tombstone is written with the stop result
		// already in place.
		m.requestStop(entry)
		<-entry.stopDoneCh

		m.removeTaskIfSame(name, entry)
	}()

	return nil
}

// StopTask stops a running task by name.
// If the task has already exited and been removed, its cached result is returned
// from the tombstone instead of ErrTaskNotFound; ErrTaskNotFound is only returned
// for names that were never registered (or were cleared by re-registration).
// Such a task has already had its Stop called by the manager when it exited, so
// the cached result is final rather than a stop that never happened.
// It waits for both Stop and Start goroutines to finish.
//
// A task that already finished cleanly therefore yields nil: the return value
// cannot distinguish "I stopped it" from "it was already gone". Use IsRunning
// or GetTaskResult when that difference matters.
// If the caller ctx expires first, StopTask returns ctx.Err(), but internal stopping continues in background.
// The provided context only bounds the caller's wait; the task Stop call uses
// the cleanup context configured by WithManagerCleanupTimeout.
func (m *Manager) StopTask(ctx context.Context, name string) error {
	if ctx == nil {
		ctx = context.Background()
	}

	entry, ok := m.getTask(name)
	if !ok {
		if tomb, result := m.getTombstone(name); tomb {
			return result
		}
		return ErrTaskNotFound
	}

	m.requestStop(entry)

	if err := waitSignalWithContext(ctx, entry.stopDoneCh); err != nil {
		return err
	}
	if err := waitSignalWithContext(ctx, entry.doneCh); err != nil {
		return err
	}

	return joinStartStop(entry.getStartErr(), entry.getStopErr())
}

// StopAll stops all currently running tasks concurrently.
// It waits for all tasks to complete shutdown before returning.
// If the caller ctx expires first, StopAll returns ctx.Err(), but background stops continue.
// The provided context only bounds the caller's wait; task Stop calls use the
// cleanup context configured by WithManagerCleanupTimeout.
// Returns any errors encountered during shutdown and previously collected task run errors.
//
// StopAll stops the tasks registered when it is called. A task started while
// it runs (for example from another task's Stop) is not stopped by this call.
func (m *Manager) StopAll(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}

	tasks := m.snapshotTasks()

	var (
		waitTimedOut atomic.Bool
		stopGroup    sync.WaitGroup
	)

	for _, entry := range tasks {
		stopGroup.Go(func() {
			m.requestStop(entry)

			err := waitSignalWithContext(ctx, entry.stopDoneCh)
			if err == nil {
				err = waitSignalWithContext(ctx, entry.doneCh)
			}
			if err != nil {
				waitTimedOut.Store(true)
			}
		})
	}

	stopGroup.Wait()
	var callerErr error
	if waitTimedOut.Load() {
		callerErr = ctx.Err()
	}
	return errors.Join(
		callerErr,
		m.resultErr(),
	)
}

// Wait blocks until all started task goroutines have exited. Because every task
// is stopped before its entry is retired, this also waits for each task's Stop to
// settle — a Stop that ignores its context can therefore block Wait, which is why
// NewManager applies defaultManagerCleanupTimeout.
//
// Tasks started while Wait is blocked, including from a running task, are
// waited for too: Wait returns once no task goroutine is left.
// It returns task run errors and stop errors accumulated over the manager's lifetime.
func (m *Manager) Wait() error {
	for {
		m.mu.RLock()
		running, idle := m.running, m.idle
		m.mu.RUnlock()
		if running == 0 {
			return m.resultErr()
		}
		<-idle
	}
}

// taskExited records that a task goroutine has finished and wakes Wait when
// it was the last one.
func (m *Manager) taskExited() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.running--
	if m.running == 0 {
		close(m.idle)
	}
}

// IsRunning checks if a task with the given name is currently running.
func (m *Manager) IsRunning(name string) bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	_, ok := m.tasks[name]
	return ok
}

// GetRunningTasks returns a slice of names of all currently running tasks.
func (m *Manager) GetRunningTasks() []string {
	m.mu.RLock()
	defer m.mu.RUnlock()

	list := make([]string, 0, len(m.tasks))
	for name := range m.tasks {
		list = append(list, name)
	}
	return list
}

// GetTaskResult reports whether the manager knows name, along with the
// accumulated start/stop error recorded for it. It resolves both currently
// registered tasks (returning the error gathered so far, which may be nil while
// still running) and tasks that have already exited but whose result is retained
// in the tombstone. found is false only for names unknown to the manager; a
// known task that has not failed reports found true with a nil err.
func (m *Manager) GetTaskResult(name string) (found bool, err error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	if entry, ok := m.tasks[name]; ok {
		return true, joinStartStop(entry.getStartErr(), entry.getStopErr())
	}
	if result, ok := m.tombstones[name]; ok {
		return true, result
	}
	return false, nil
}

// GetTaskCount returns the number of currently running tasks.
func (m *Manager) GetTaskCount() int {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return len(m.tasks)
}

func (m *Manager) getTask(name string) (*managedTask, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	entry, ok := m.tasks[name]
	if !ok {
		return nil, false
	}
	return entry, true
}

func (m *Manager) snapshotTasks() map[string]*managedTask {
	m.mu.RLock()
	defer m.mu.RUnlock()

	return maps.Clone(m.tasks)
}

// removeTaskIfSame retires expected and records its result. The run goroutine
// calls it once its task's Stop has settled, so the recorded result is already
// complete. It only ever touches the entry belonging to the same run, so a task
// restarted under the same name is never clobbered by a straggler from the
// previous run.
func (m *Manager) removeTaskIfSame(name string, expected *managedTask) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if current, ok := m.tasks[name]; !ok || current != expected {
		return
	}
	delete(m.tasks, name)
	m.putTombstone(name, expected)
}

// putTombstone records expected's result, evicting the oldest entry when the
// retention cap is reached. Callers must hold m.mu.
func (m *Manager) putTombstone(name string, expected *managedTask) {
	result := joinStartStop(expected.getStartErr(), expected.getStopErr())
	if _, ok := m.tombstones[name]; !ok {
		for len(m.tombstones) >= maxTombstones && len(m.tombstoneOrder) > 0 {
			oldest := m.tombstoneOrder[0]
			m.tombstoneOrder = slices.Delete(m.tombstoneOrder, 0, 1)
			delete(m.tombstones, oldest)
		}
		m.tombstoneOrder = append(m.tombstoneOrder, name)
	}
	m.tombstones[name] = result
}

// dropTombstone forgets a retained result. Callers must hold m.mu.
func (m *Manager) dropTombstone(name string) {
	if _, ok := m.tombstones[name]; !ok {
		return
	}
	delete(m.tombstones, name)
	if idx := slices.Index(m.tombstoneOrder, name); idx >= 0 {
		m.tombstoneOrder = slices.Delete(m.tombstoneOrder, idx, idx+1)
	}
}

func (m *Manager) getTombstone(name string) (bool, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	result, ok := m.tombstones[name]
	return ok, result
}

func (m *Manager) requestStop(entry *managedTask) {
	entry.stopOnce.Do(func() {
		entry.stopping.Store(true)
		go func() {
			defer close(entry.stopDoneCh)
			// Start's ctx outlives Stop, so that work in flight can drain. A Stop
			// that overruns its budget loses that protection.
			defer entry.cancel()

			log.Infof("<manager> %s stopping", entry.name)

			stopCtx, stopCancel := m.newCleanupContext()
			defer stopCancel()
			defer context.AfterFunc(stopCtx, entry.cancel)()

			err := guard(stopCtx, entry.name, entry.task.Stop)
			if err != nil {
				logTaskError(entry.name, err)
				m.stopErr.add(err)
			} else {
				log.Infof("<manager> %s stopped", entry.name)
			}
			entry.setStopErr(err)
		}()
	})
}

func (m *Manager) newCleanupContext() (context.Context, context.CancelFunc) {
	if m.opts.cleanupTimeout <= 0 {
		return context.Background(), func() {}
	}
	return context.WithTimeout(context.Background(), m.opts.cleanupTimeout)
}

func (m *Manager) resultErr() error {
	return joinStartStop(m.startErr.join(), m.stopErr.join())
}

func logTaskError(name string, err error) {
	log.Error(name+" error", log.String("task", name), log.Err(err))
}

func waitSignalWithContext(ctx context.Context, ch <-chan struct{}) error {
	select {
	case <-ch:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

type taskPanicError struct {
	name  string
	value any
}

func (e *taskPanicError) Error() string {
	return fmt.Sprintf("%s panic: %v", e.name, e.value)
}

func (e *taskPanicError) Unwrap() error {
	err, _ := e.value.(error)
	return err
}

func isTaskPanic(err error) bool {
	_, ok := errors.AsType[*taskPanicError](err)
	return ok
}

// guard calls fn, a task's Start or Stop, and prefixes its error with name. A
// panic becomes an error.
func guard(ctx context.Context, name string, fn func(context.Context) error) (err error) {
	defer func() {
		if r := recover(); r != nil {
			safe.LogRecovered(name, r)
			err = &taskPanicError{name: name, value: r}
		}
	}()
	if err := fn(ctx); err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	return nil
}

func isNilTask(t task.Task) bool {
	if t == nil {
		return true
	}
	v := reflect.ValueOf(t)
	switch v.Kind() {
	case reflect.Pointer, reflect.Map, reflect.Slice, reflect.Func, reflect.Chan, reflect.Interface:
		return v.IsNil()
	default:
		return false
	}
}
