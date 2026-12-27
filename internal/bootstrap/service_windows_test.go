package bootstrap

import (
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc"
	"path/filepath"
	"testing"
	"time"
)

func TestSetup(t *testing.T) {
	for _, state := range []svc.State{svc.Running, svc.StartPending, svc.Stopped, 0} {
		count, calls := 0, 0
		e := ensure(func() (svc.Status, error) {
			calls++
			if calls > 1 {
				return svc.Status{State: svc.Running}, nil
			}
			if state == 0 {
				return svc.Status{}, windows.ERROR_SERVICE_DOES_NOT_EXIST
			}
			return svc.Status{State: state}, nil
		}, func() error { count++; return nil }, func(time.Duration) {})
		want := 0
		if state == 0 || state == svc.Stopped {
			want = 1
		}
		if e != nil || count != want {
			t.Fatalf("state %d calls %d err %v", state, count, e)
		}
	}
}
func TestPayload(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "app")
	if e := stage(dir); e != nil {
		t.Fatal(e)
	}
	if stage(dir) == nil {
		t.Fatal("overwrote directory")
	}
	if e := cleanup(dir); e != nil {
		t.Fatal(e)
	}
}
func TestTrayStop(t *testing.T) {
	for _, tc := range []struct {
		states []svc.State
		calls  int
	}{
		{[]svc.State{svc.Stopped}, 0},
		{[]svc.State{svc.StopPending, svc.Stopped}, 0},
		{[]svc.State{svc.StartPending, svc.Running, svc.Running, svc.StopPending, svc.Stopped}, 1},
	} {
		i, n := 0, 0
		e := stopAndWait(func() (svc.Status, error) { s := tc.states[i]; i++; return svc.Status{State: s}, nil }, func() error { n++; return nil }, func(time.Duration) {})
		if e != nil || n != tc.calls || i != len(tc.states) {
			t.Fatal(n, i, e)
		}
	}
	for _, err := range []error{windows.ERROR_ACCESS_DENIED, nil} {
		if stopAndWait(func() (svc.Status, error) { return svc.Status{State: svc.Running}, nil }, func() error { return err }, func(time.Duration) {}) == nil {
			t.Fatal("quit without confirming stop")
		}
	}
}
