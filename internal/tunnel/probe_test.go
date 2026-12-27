package tunnel

import (
	"fmt"
	"golang.zx2c4.com/wireguard/tun/tuntest"
	"net"
	"strings"
	"testing"
	"time"
)

func TestProbePort(t *testing.T) {
	conn, e := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if e != nil {
		t.Fatal(e)
	}
	defer conn.Close()
	s := identity(t)
	d, e := openWire(tuntest.NewChannelTUN().TUN(), Config{Mesh: true, private: s.key.Bytes()})
	if e != nil {
		t.Fatal(e)
	}
	defer d.Close()
	if e = d.probe(conn.LocalAddr().String(), strings.Repeat("a", 43)); e != nil {
		t.Fatal(e)
	}
	conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	var buf [64]byte
	n, addr, e := conn.ReadFromUDP(buf[:])
	if e != nil || n != 47 {
		t.Fatal(e)
	}
	raw, _ := d.IpcGet()
	if !strings.Contains(raw, fmt.Sprintf("listen_port=%d\n", addr.Port)) {
		t.Fatal("different port")
	}
}
