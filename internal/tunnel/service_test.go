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

func identity(t *testing.T) *Service {
	t.Helper()
	s, e := New(nil)
	if e != nil {
		t.Fatal(e)
	}
	return s
}
func TestValidation(t *testing.T) {
	a, b := identity(t), identity(t)
	for _, r := range []Request{{"create", a.state.PublicKey, ""}, {"join", b.state.PublicKey, "10.66.0.2:51820"}, {"create", "invalid", ""}, {"join", b.state.PublicKey, ""}, {"bad", b.state.PublicKey, ""}} {
		if a.Start(r) == nil {
			t.Fatal("accepted invalid request")
		}
	}
}
func TestEncryptedPair(t *testing.T) {
	a, b := identity(t), identity(t)
	ca, e := a.config(Request{"create", b.state.PublicKey, ""})
	if e != nil {
		t.Fatal(e)
	}
	ca.Port = 0
	x, y := tuntest.NewChannelTUN(), tuntest.NewChannelTUN()
	da, e := openWire(x.TUN(), ca)
	if e != nil {
		t.Fatal(e)
	}
	defer da.Close()

	cfg, _ := da.IpcGet()
	var n int
	for _, line := range strings.Split(cfg, "\n") {
		if _, err := fmt.Sscanf(line, "listen_port=%d", &n); err == nil {
			break
		}
	}
	cb, e := b.config(Request{"join", a.state.PublicKey, "192.168.1.1:51820"})
	if e != nil {
		t.Fatal(e)
	}
	cb.Port = 0
	cb.Endpoint = netip.AddrPortFrom(netip.MustParseAddr("127.0.0.1"), uint16(n))
	db, e := openWire(y.TUN(), cb)
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	send := func(src, dst *tuntest.ChannelTUN, c Config) {
		packet := tuntest.Ping(c.Peer, c.Local)
		select {
		case src.Outbound <- packet:
		case <-time.After(3 * time.Second):
			t.Fatal("send timeout")
		}
		select {
		case got := <-dst.Inbound:
			if !bytes.Equal(got, packet) {
				t.Fatal("payload mismatch")
			}
		case <-time.After(5 * time.Second):
			t.Fatal("receive timeout")
		}
	}
	send(y, x, cb)
	send(x, y, ca)
	for _, d := range []wireSession{da, db} {
		if h, e := d.LastHandshake(); e != nil || h == 0 {
			t.Fatal("no handshake")
		}
	}
}

type stubDriver struct {
	opened int
	closed int
}

func (d *stubDriver) Open(Config) (Session, error) {
	d.opened++
	if d.opened == 1 {
		return nil, fmt.Errorf("failed")
	}
	return d, nil
}
func (d *stubDriver) Close()                        { d.closed++ }
func (d *stubDriver) LastHandshake() (int64, error) { return 123, nil }
func TestSessionLifecycle(t *testing.T) {
	d := &stubDriver{}
	s := identity(t)
	s.driver = d
	r := Request{Role: "create", PeerKey: identity(t).state.PublicKey}
	if s.Start(r) == nil {
		t.Fatal("expected failure")
	}
	if st, _ := s.Status(); st.Running {
		t.Fatal("failed session active")
	}
	if err := s.Start(r); err != nil {
		t.Fatal(err)
	}
	if s.Start(r) == nil || d.opened != 2 {
		t.Fatal("duplicate open")
	}
	if st, err := s.Status(); err != nil || !st.Running || st.Handshake != 123 {
		t.Fatal("status")
	}
	s.Stop()
	s.Stop()
	if st, _ := s.Status(); st.Running || st.Handshake != 0 || d.closed != 1 {
		t.Fatal("cleanup")
	}
}
