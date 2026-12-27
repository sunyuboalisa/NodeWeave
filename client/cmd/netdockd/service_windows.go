package main

import (
	"context"
	"golang.org/x/sys/windows/svc"
	"netdock/internal/local"
	"os"
	"time"
)

type handler struct{ owner string }

func (h handler) Execute(_ []string, requests <-chan svc.ChangeRequest, updates chan<- svc.Status) (bool, uint32) {
	updates <- svc.Status{State: svc.StartPending, WaitHint: 10000}
	l, e := local.Listen(h.owner)
	if e != nil {
		return true, 1
	}
	defer startDNS()()
	ctx, cancel := context.WithCancel(context.Background())
	m := &fleet{ctx: ctx}
	defer func() {
		updates <- svc.Status{State: svc.StopPending, WaitHint: 15000}
		cancel()
		l.Close()
		m.close()
	}()
	failed := make(chan struct{})
	go func() {
		defer close(failed)
		for {
			c, e := l.Accept()
			if e != nil {
				return
			}
			go local.Serve(c, m.handle)
		}
	}()
	go func() {
		t := time.NewTicker(15 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				m.tick()
			}
		}
	}()
	current := svc.Status{State: svc.Running, Accepts: svc.AcceptStop | svc.AcceptShutdown}
	updates <- current
	for {
		select {
		case <-failed:
			return true, 2
		case req, ok := <-requests:
			if !ok || req.Cmd == svc.Stop || req.Cmd == svc.Shutdown {
				return false, 0
			}
			if req.Cmd == svc.Interrogate {
				updates <- current
			}
		}
	}
}
func main() {
	if len(os.Args) != 2 {
		os.Exit(2)
	}
	sid := os.Args[1]
	if e := svc.Run(local.Name(sid), handler{sid}); e != nil {
		os.Exit(1)
	}
}
