package local

import (
	"fmt"
	"github.com/Microsoft/go-winio"
	"golang.org/x/sys/windows"
	"netdock/internal/tunnel"
	"os"
	"testing"
	"time"
)

func TestUnregisteredPipeRejected(t *testing.T) {
	sid, e := Owner()
	if e != nil {
		t.Fatal(e)
	}
	testSID := fmt.Sprintf("S-1-5-21-32-42-57-%d", os.Getpid())
	l, e := winio.ListenPipe(address(testSID), &winio.PipeConfig{SecurityDescriptor: "D:P(A;;GA;;;SY)(A;;GRGW;;;" + sid + ")"})
	if e != nil {
		t.Fatal(e)
	}
	defer l.Close()
	go func() {
		c, err := l.Accept()
		if err == nil {
			Serve(c, func(Message) (tunnel.State, error) { return tunnel.State{}, nil })
		}
	}()
	wait := time.Second
	c, e := winio.DialPipe(address(testSID), &wait)
	if e != nil {
		t.Fatal(e)
	}
	defer c.Close()
	var pid uint32
	if e = windows.GetNamedPipeServerProcessId(windows.Handle(c.(interface{ Fd() uintptr }).Fd()), &pid); e != nil || pid != uint32(os.Getpid()) {
		t.Fatal("pipe PID", e)
	}
	if trusted(c, testSID) == nil {
		t.Fatal("trusted unregistered process")
	}
}
