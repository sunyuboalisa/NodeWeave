//go:build linux || darwin

package main

import (
	"context"
	"net"
	"netdock/internal/local"
	"netdock/internal/tunnel"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"
)

func serveDesktop(l net.Listener, uid uint64) {
	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGTERM, os.Interrupt)
	defer cancel()
	f := &fleet{ctx: ctx}
	go func() {
		t := time.NewTicker(15 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				l.Close()
				return
			case <-t.C:
				f.tick()
			}
		}
	}()
	defer startDNS()()
	var wg sync.WaitGroup
	for {
		c, e := l.Accept()
		if e != nil {
			break
		}
		if !authorized(c, uint32(uid)) {
			c.Close()
			continue
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			local.Serve(c, func(m local.Message) (tunnel.State, error) {
				if m.Action == "shutdown" {
					cancel()
					f.close()
					return tunnel.State{}, nil
				}
				return f.handle(m)
			})
		}()
	}
	cancel()
	wg.Wait()
	f.close()
}
