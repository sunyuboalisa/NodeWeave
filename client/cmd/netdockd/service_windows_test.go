package main

import (
	"fmt"
	"golang.org/x/sys/windows/svc"
	"os"
	"testing"
	"time"
)

func TestServiceLifecycle(t *testing.T) {
	h := handler{fmt.Sprintf("S-1-5-21-32-42-57-%d", os.Getpid())}
	req := make(chan svc.ChangeRequest, 1)
	updates := make(chan svc.Status, 4)
	done := make(chan uint32, 1)
	go func() { _, code := h.Execute(nil, req, updates); done <- code }()
	req <- svc.ChangeRequest{Cmd: svc.Stop}
	select {
	case code := <-done:
		if code != 0 {
			t.Fatalf("exit %d", code)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("shutdown timed out")
	}
	for _, want := range []svc.State{svc.StartPending, svc.Running, svc.StopPending} {
		select {
		case st := <-updates:
			if st.State != want {
				t.Fatal("state", st.State)
			}
		default:
			t.Fatal("missing transition")
		}
	}
}
