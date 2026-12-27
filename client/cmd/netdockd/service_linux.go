package main

import (
	"context"
	"golang.org/x/sys/unix"
	"log"
	"net"
	"netdock/internal/local"
	"netdock/internal/tunnel"
	"os"
	"os/signal"
	"strconv"
	"sync"
	"syscall"
	"time"
)

// Linux keeps the host firewall unchanged.
func roomFirewall(int, string, string) error { return nil }
func authorized(c net.Conn, uid uint32) bool {
	u, ok := c.(*net.UnixConn)
	if !ok {
		return false
	}
	raw, err := u.SyscallConn()
	if err != nil {
		return false
	}
	valid := false
	err = raw.Control(func(fd uintptr) {
		cred, e := unix.GetsockoptUcred(int(fd), unix.SOL_SOCKET, unix.SO_PEERCRED)
		valid = e == nil && cred.Uid == uid
	})
	return err == nil && valid
}
func configureDNS(bool) error { return nil }
func main() {
	if len(os.Args) == 2 && os.Args[1] == "gateway" {
		if err := runGateway(); err != nil {
			log.Fatal(err)
		}
		return
	}
	if len(os.Args) != 2 {
		log.Fatal("missing uid")
	}
	uid, err := strconv.ParseUint(os.Args[1], 10, 32)
	if err != nil {
		log.Fatal(err)
	}
	fd := os.NewFile(3, "systemd")
	l, e := net.FileListener(fd)
	if e != nil {
		log.Fatal(e)
	}
	fd.Close()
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
