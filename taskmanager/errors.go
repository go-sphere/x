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
