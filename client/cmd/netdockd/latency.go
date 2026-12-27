package main

import (
	"context"
	"net/netip"
	"netdock/internal/direct"
	"sync"
	"time"
)

func slot(ip string) int {
	a, e := netip.ParseAddr(ip)
	if e != nil || !a.Is4() {
		return 0
	}
	return int(a.As4()[3])
}
func measure(parent context.Context, local string, recent []string) map[int]int {
	row := map[int]int{}
	ctx, cancel := context.WithTimeout(parent, 2500*time.Millisecond)
	defer cancel()
	var mu sync.Mutex
	var wg sync.WaitGroup
	queue := make(chan string, len(recent))
	for _, ip := range recent {
		queue <- ip
	}
	close(queue)
	for i := 0; i < min(12, len(recent)); i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for ip := range queue {
				if ctx.Err() != nil {
					return
				}
				probe, done := context.WithTimeout(ctx, 900*time.Millisecond)
				us := direct.Ping(probe, local, ip)
				done()
				if us > 0 {
					mu.Lock()
					row[slot(ip)] = us
					mu.Unlock()
				}
			}
		}()
	}
	wg.Wait()
	return row
}
