package main

import (
	"crypto/subtle"
	"encoding/binary"
	"io"
	"net"
	"net/netip"
	"netdock/server/registry"

	"time"
)

type forwarded struct {
	net.Conn
	source net.Addr
}

func (c *forwarded) RemoteAddr() net.Addr { return c.source }

type bridgeListener struct {
	net.Listener
	ready chan net.Conn
}

func (l *bridgeListener) Accept() (net.Conn, error) {
	c, ok := <-l.ready
	if !ok {
		return nil, net.ErrClosed
	}
	return c, nil
}
func bridged(base net.Listener, key []byte, r *registry.Registry) net.Listener {
	l := &bridgeListener{base, make(chan net.Conn, 128)}
	go func() {
		slots := make(chan struct{}, 128)
		for {
			c, e := base.Accept()
			if e != nil {
				for i := 0; i < cap(slots); i++ {
					slots <- struct{}{}
				}
				close(l.ready)
				return
			}
			select {
			case slots <- struct{}{}:
			default:
				c.Close()
				continue
			}
			go func() {
				defer func() { <-slots }()
				c.SetReadDeadline(time.Now().Add(3 * time.Second))
				var h [39]byte
				if _, e := io.ReadFull(c, h[:]); e != nil || subtle.ConstantTimeCompare(key, h[:32]) != 1 {
					c.Close()
					return
				}
				src := netip.AddrPortFrom(netip.AddrFrom4([4]byte(h[32:36])), binary.BigEndian.Uint16(h[36:38]))
				if h[38] == 0 {
					c.SetReadDeadline(time.Time{})
					select {
					case l.ready <- &forwarded{c, net.TCPAddrFromAddrPort(src)}:
					default:
						c.Close()
					}
					return
				}
				defer c.Close()
				var b [47]byte
				if h[38] == 1 {
					if _, e := io.ReadFull(c, b[:]); e == nil && string(b[:4]) == "ND01" {
						r.ObserveForwarded(src, string(b[4:]))
					}
				}
			}()
		}
	}()
	return l
}
