package main

import (
	"context"
	"errors"

	"netdock/internal/local"
	"netdock/internal/tunnel"
	"sync"
)

type fleet struct {
	ctx  context.Context
	mu   sync.Mutex
	nets [255]*manager
}

func (f *fleet) handle(msg local.Message) (tunnel.State, error) {
	id := msg.Room
	if id < 0 || id >= len(f.nets) {
		return tunnel.State{}, errors.New("无效网络")
	}
	if id != 0 {
		switch msg.Action {
		case "room-plan":
		case "room-refresh":
			msg.Action = "refresh"
		case "room-start":
			msg.Action = "start"
		case "room-stop":
			msg.Action = "stop"
		case "room-status":
			msg.Action = "status"
		default:
			return tunnel.State{}, errors.New("无效的网络操作")
		}
	}
	f.mu.Lock()
	if f.nets[id] == nil {
		f.nets[id] = &manager{ctx: f.ctx, room: id}
	}
	m := f.nets[id]
	f.mu.Unlock()
	if msg.Action == "refresh" || msg.Action == "room-plan" {
		m.ticking.Lock()
		defer m.ticking.Unlock()
	}
	return m.handle(msg)
}
func (f *fleet) tick() {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, m := range f.nets {
		if m != nil && m.ticking.TryLock() {
			go func() { defer m.ticking.Unlock(); m.tick() }()
		}
	}
}
func (f *fleet) close() {
	f.mu.Lock()
	defer f.mu.Unlock()
	var wg sync.WaitGroup
	for _, m := range f.nets {
		if m != nil {
			wg.Add(1)
			go func() { defer wg.Done(); m.Lock(); defer m.Unlock(); m.stop() }()
		}
	}
	wg.Wait()
}
