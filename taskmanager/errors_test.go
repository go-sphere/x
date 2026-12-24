package taskmanager

import (
	"errors"
	"fmt"
	"testing"
)

func TestErrorListKeepsTheNewest(t *testing.T) {
	l := errorList{limit: 2}
	if err := l.join(); err != nil {
		t.Fatalf("empty join = %v, want nil", err)
	}
	errs := make([]error, 4)
	for i := range errs {
		errs[i] = fmt.Errorf("e%d", i)
		l.add(errs[i])
	}
	err := l.join()
	if errors.Is(err, errs[1]) || !errors.Is(err, errs[2]) || !errors.Is(err, errs[3]) {
		t.Errorf("join = %v, want only the newest two", err)
	}
	if want := "2 earlier errors dropped\ne2\ne3"; err.Error() != want {
		t.Errorf("join = %q, want %q", err, want)
	}
}
