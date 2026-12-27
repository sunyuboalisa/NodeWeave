package tunnel

import (
	"bytes"
	"fmt"
	"golang.zx2c4.com/wireguard/tun/tuntest"
	"net/netip"
	"strings"
	"testing"
	"time"
)

func TestThreeWay(t *testing.T) {
	var wire [3]wireSession
	var adapters [3]*tuntest.ChannelTUN
	var peers [3]Peer
	for i := range wire {
		s := identity(t)
		adapters[i] = tuntest.NewChannelTUN()
		d, e := openWire(adapters[i].TUN(), Config{Mesh: true, private: s.key.Bytes()})
		if e != nil {
			t.Fatal(e)
		}
		defer d.Close()
		wire[i] = d
		cfg, _ := d.IpcGet()
		var n int
		for _, line := range strings.Split(cfg, "\n") {
			if _, err := fmt.Sscanf(line, "listen_port=%d", &n); err == nil {
				break
			}
		}
		peers[i] = Peer{Key: s.state.PublicKey, IP: fmt.Sprintf("10.66.0.%d", i+1), Endpoint: fmt.Sprintf("127.0.0.1:%d", n)}
	}
	for i, d := range wire {
		if e := d.Reconfigure(nil, []Peer{peers[(i+1)%3], peers[(i+2)%3]}); e != nil {
			t.Fatal(e)
		}
	}
	for i := range wire {
		for j := range wire {
			if i == j {
				continue
			}
			packet := tuntest.Ping(netip.MustParseAddr(peers[j].IP), netip.MustParseAddr(peers[i].IP))
			select {
			case adapters[i].Outbound <- packet:
			case <-time.After(3 * time.Second):
				t.Fatal("send timeout")
			}
			select {
			case got := <-adapters[j].Inbound:
				if !bytes.Equal(got, packet) {
					t.Fatal("mismatch")
				}
			case <-time.After(6 * time.Second):
				t.Fatalf("%d -> %d timeout", i, j)
			}
		}
	}
	for i, d := range wire {
		st, e := meshState(State{Peers: []Peer{peers[(i+1)%3], peers[(i+2)%3]}}, d)
		for _, p := range st.Peers {
			if !p.Measured || p.Rx == 0 || p.Tx == 0 || p.Endpoint == "" {
				t.Fatal("missing traffic")
			}
		}
		if e != nil || st.Peers[0].Handshake == 0 || st.Peers[1].Handshake == 0 {
			t.Fatal("handshake missing", e)
		}
	}
}
