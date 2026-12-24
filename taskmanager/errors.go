package taskmanager

import (
	"errors"
	"fmt"
	"slices"
	"sync"
)

// errorList collects errors from concurrent tasks. It keeps the newest limit
// errors, because a manager lives as long as the process, and reports how many
// older ones it dropped.
type errorList struct {
	limit int

	mu      sync.Mutex
	errs    []error
	dropped int
}

func (l *errorList) add(err error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.errs = append(l.errs, err)
	if drop := len(l.errs) - l.limit; drop > 0 {
		l.errs = slices.Delete(l.errs, 0, drop)
		l.dropped += drop
	}
}

func (l *errorList) join() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.dropped == 0 {
		return errors.Join(l.errs...)
	}
	return errors.Join(append([]error{fmt.Errorf("%d earlier errors dropped", l.dropped)}, l.errs...)...)
}

// joinStartStop joins the errors collected from Start and from Stop. A task that
// is itself a task.Group fails once but may be reported twice, as its Start
// result and again as its Stop result: up to sphere v0.0.8, Group.Stop returns
// what Start returned. A Stop error that wraps the very joined error a Start error
// already carries is left out. Only a joined error (errors.Join, which is what
// a Group reports) is matched this way: a shared sentinel such as
// context.DeadlineExceeded says nothing about whether two failures are the same
// one, and dropping a real Stop failure for it would hide it.
func joinStartStop(start, stop error) error {
	return errors.Join(start, dropReported(stop, start))
}

// isJoined reports whether err is an errors.Join result or the like: an error
// that holds several others.
func isJoined(err error) bool {
	_, ok := err.(interface{ Unwrap() []error })
	return ok
}

// dropReported returns the errors of stop that do not wrap an error already in
// reported. stop is either the join of a manager's accumulated Stop errors or the
// single Stop error recorded for one task.
func dropReported(stop, reported error) error {
	if stop == nil || reported == nil {
		return stop
	}
	joined, ok := stop.(interface{ Unwrap() []error })
	if !ok {
		if wrapsReported(stop, reported) {
			return nil
		}
		return stop
	}
	var kept []error
	for _, err := range joined.Unwrap() {
		if wrapsReported(err, reported) {
			continue
		}
		kept = append(kept, err)
	}
	return errors.Join(kept...)
}

// wrapsReported reports whether err wraps a joined error that reported
// already carries.
func wrapsReported(err, reported error) bool {
	inner := errors.Unwrap(err)
	return inner != nil && isJoined(inner) && errors.Is(reported, inner)
}
