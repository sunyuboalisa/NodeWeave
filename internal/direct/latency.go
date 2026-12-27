package direct

import (
	"context"
	"fmt"
	"net"
	"time"
)

// Ping measures one application round trip after TCP connection setup.
func Ping(ctx context.Context, local, peer string) int {
	d := net.Dialer{LocalAddr: &net.TCPAddr{IP: net.ParseIP(local)}}
	c, err := d.DialContext(ctx, "tcp4", net.JoinHostPort(peer, fmt.Sprint(port)))
	if err != nil {
		return 0
	}
	defer c.Close()
	deadline := time.Now().Add(2 * time.Second)
	if t, ok := ctx.Deadline(); ok && t.Before(deadline) {
		deadline = t
	}
	c.SetDeadline(deadline)
	start := ticks()
	if offer(c, header{Kind: "ping"}) != nil || expect(c, 1) != nil {
		return 0
	}
	return max(1, int(seconds(ticks()-start)*1e6))
}
