package tunnel

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"golang.zx2c4.com/wireguard/tun"
	"gvisor.dev/gvisor/pkg/buffer"
	"gvisor.dev/gvisor/pkg/tcpip"
	"gvisor.dev/gvisor/pkg/tcpip/adapters/gonet"
	"gvisor.dev/gvisor/pkg/tcpip/header"
	"gvisor.dev/gvisor/pkg/tcpip/link/channel"
	"gvisor.dev/gvisor/pkg/tcpip/network/ipv4"
	"gvisor.dev/gvisor/pkg/tcpip/stack"
	"gvisor.dev/gvisor/pkg/tcpip/transport/tcp"
	"gvisor.dev/gvisor/pkg/tcpip/transport/udp"
	"gvisor.dev/gvisor/pkg/waiter"
	"io"
	"net"
	"net/netip"
	"netdock/internal/control"
	"os"
	"strings"
	"sync"
	"time"
)

// Only locally addressed traffic reaches the host. Forwarding is isolated from
// system-wide IP forwarding, NAT and firewall settings.
type routedTun struct {
	tun.Device
	local    netip.Addr
	mu       sync.RWMutex
	gateways []*gateway
	maps     []mapping
	seen     sightings
	packets  chan []byte
	done     chan struct{}
	once     sync.Once
}

func wrapTun(t tun.Device, local netip.Addr) *routedTun {
	r := &routedTun{Device: t, local: local, packets: make(chan []byte, 64), done: make(chan struct{})}
	go r.pump()
	return r
}
func (r *routedTun) pump() {
	bufs := make([][]byte, r.BatchSize())
	sizes := make([]int, len(bufs))
	for i := range bufs {
		bufs[i] = make([]byte, 65535+16)
	}
	for {
		n, e := r.Device.Read(bufs, sizes, 16)
		for i := 0; i < n; i++ {
			if sizes[i] > 0 {
				packet := r.outbound(bufs[i][16 : 16+sizes[i]])
				if packet == nil {
					continue
				}
				select {
				case r.packets <- append([]byte(nil), packet...):
				case <-r.done:
					return
				}
			}
		}
		if e != nil {
			r.Close()
			return
		}
	}
}
func (r *routedTun) Read(b [][]byte, sizes []int, off int) (int, error) {
	for i := range b {
		var p []byte
		if i == 0 {
			select {
			case <-r.done:
				return 0, os.ErrClosed
			case p = <-r.packets:
			}
		} else {
			select {
			case p = <-r.packets:
			default:
				return i, nil
			}
		}
		if len(p) > len(b[i])-off {
			return i, io.ErrShortBuffer
		}
		sizes[i] = copy(b[i][off:], p)
	}
	return len(b), nil
}
func (r *routedTun) Write(bs [][]byte, off int) (int, error) {
	local := make([][]byte, 0, len(bs))
	for _, b := range bs {
		if len(b) < off+20 || b[off]>>4 != 4 {
			continue
		}
		p := b[off:]
		dst := netip.AddrFrom4([4]byte(p[16:20]))
		if dst == r.local {
			if p[9] == request || p[9] == reply {
				inner := r.inbound(p)
				if inner == nil {
					continue
				}
				copy(p, inner)
				p = p[:len(inner)]
				b = b[:off+len(inner)]
			}
			src := netip.AddrFrom4([4]byte(p[12:16]))
			if hasPayload(p) {
				r.seen.add(src)
			}
			local = append(local, b)
			continue
		}
		r.mu.RLock()
		for _, g := range r.gateways {
			if !g.via.IsValid() {
				g.feed(p, dst)
			}
		}
		r.mu.RUnlock()
	}
	if len(local) > 0 {
		if _, e := r.Device.Write(local, off); e != nil {
			return 0, e
		}
	}
	return len(bs), nil
}
func (r *routedTun) swap(g []*gateway) {
	r.mu.Lock()
	old := r.gateways
	r.gateways = g
	r.mu.Unlock()
	for _, old := range old {
		old.cancel()
		old.stack.Close()
		old.link.Close()
	}
}
func (r *routedTun) Close() error {
	r.once.Do(func() { close(r.done); r.swap(nil); r.Device.Close() })
	return nil
}

type sightings struct {
	mu  sync.Mutex
	ips map[netip.Addr]time.Time
}

func (s *sightings) add(ip netip.Addr) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ips == nil {
		s.ips = map[netip.Addr]time.Time{}
	}
	now := time.Now()
	if now.Sub(s.ips[ip]) < time.Second {
		return
	}
	if len(s.ips) >= 256 {
		for k, v := range s.ips {
			if now.Sub(v) > 5*time.Minute {
				delete(s.ips, k)
			}
		}
	}
	if len(s.ips) < 256 {
		s.ips[ip] = now
	}
}
func (s *sightings) list() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []string
	for k, v := range s.ips {
		if time.Since(v) < 5*time.Minute {
			out = append(out, k.String())
		}
	}
	return out
}
func hasPayload(p []byte) bool {
	h := int(p[0]&15) * 4
	if h < 20 || len(p) < h+8 {
		return false
	}
	if p[9] == 17 {
		return len(p) > h+8
	}
	return p[9] == 6 && len(p) >= h+20 && len(p) > h+int(p[h+12]>>4)*4
}

type gateway struct {
	via     netip.Addr
	rule    control.Share
	seen    sightings
	ctx     context.Context
	cancel  context.CancelFunc
	stack   *stack.Stack
	link    *channel.Endpoint
	prefix  netip.Prefix
	source  netip.Addr
	allowed map[netip.Addr]bool
	slots   chan struct{}
}

func localSource(p netip.Prefix) (netip.Addr, error) {
	cards, e := net.Interfaces()
	if e != nil {
		return netip.Addr{}, e
	}
	for _, card := range cards {
		if card.Flags&net.FlagUp == 0 || card.Flags&net.FlagLoopback != 0 || strings.HasPrefix(card.Name, "NetDock") {
			continue
		}
		addrs, _ := card.Addrs()
		for _, a := range addrs {
			n, e := netip.ParsePrefix(a.String())
			if e == nil && n.Addr().Is4() && n.Bits() <= p.Bits() && n.Contains(p.Addr()) {
				if p.Bits() == 32 && n.Bits() <= 30 && (p.Addr() == n.Masked().Addr() || !n.Contains(p.Addr().Next())) {
					return netip.Addr{}, errors.New("不可共享网络地址或广播地址")
				}
				return n.Addr(), nil
			}
		}
	}
	return netip.Addr{}, errors.New("只能发布本机直连的私有 IPv4 网段")
}
func (g *gateway) feed(p []byte, dst netip.Addr) {
	if len(p) < 20 {
		return
	}
	h := int(p[0]&15) * 4
	if h < 20 || len(p) < h+4 || binary.BigEndian.Uint16(p[6:8])&0x3fff != 0 {
		return
	}
	proto := "tcp"
	if p[9] == 17 {
		proto = "udp"
	}
	if !g.rule.Allows(proto, binary.BigEndian.Uint16(p[h+2:h+4])) {
		return
	}
	src := netip.AddrFrom4([4]byte(p[12:16]))
	if !g.allowed[src] || !g.prefix.Contains(dst) || dst == g.source || (g.prefix.Bits() != 32 && (dst == g.prefix.Addr() || !g.prefix.Contains(dst.Next()))) || (p[9] != 6 && p[9] != 17) {
		return
	}
	pkt := stack.NewPacketBuffer(stack.PacketBufferOptions{Payload: buffer.MakeWithData(append([]byte(nil), p...))})
	g.link.InjectInbound(ipv4.ProtocolNumber, pkt)
	pkt.DecRef()
}
func newGateway(prefix netip.Prefix, source netip.Addr, allowed map[netip.Addr]bool, send chan []byte, via ...netip.Addr) (*gateway, error) {
	ctx, cancel := context.WithCancel(context.Background())
	s := stack.New(stack.Options{NetworkProtocols: []stack.NetworkProtocolFactory{ipv4.NewProtocol}, TransportProtocols: []stack.TransportProtocolFactory{tcp.NewProtocol, udp.NewProtocol}})
	link := channel.New(128, 1420, "")
	g := &gateway{ctx: ctx, cancel: cancel, stack: s, link: link, prefix: prefix, source: source, allowed: allowed, slots: make(chan struct{}, 128)}
	if len(via) > 0 {
		g.via = via[0]
	}
	if s.CreateNIC(1, link) != nil || s.SetPromiscuousMode(1, true) != nil || s.SetSpoofing(1, true) != nil {
		cancel()
		s.Close()
		link.Close()
		return nil, errors.New("子网网关初始化失败")
	}
	s.AddRoute(tcpip.Route{Destination: header.IPv4EmptySubnet, NIC: 1})
	tf := tcp.NewForwarder(s, 0, 64, func(r *tcp.ForwarderRequest) {
		select {
		case g.slots <- struct{}{}:
		default:
			r.Complete(true)
			return
		}
		var q waiter.Queue
		id := r.ID()
		ep, e := r.CreateEndpoint(&q)
		r.Complete(e != nil)
		if e != nil {
			<-g.slots
			return
		}
		g.proxy("tcp4", id, gonet.NewTCPConn(&q, ep))
	})
	uf := udp.NewForwarder(s, func(r *udp.ForwarderRequest) {
		select {
		case g.slots <- struct{}{}:
		default:
			return
		}
		var q waiter.Queue
		ep, e := r.CreateEndpoint(&q)
		if e != nil {
			<-g.slots
			return
		}
		go g.proxy("udp4", r.ID(), gonet.NewUDPConn(&q, ep))
	})
	s.SetTransportProtocolHandler(tcp.ProtocolNumber, tf.HandlePacket)
	s.SetTransportProtocolHandler(udp.ProtocolNumber, uf.HandlePacket)
	go func() {
		for {
			pkt := link.ReadContext(ctx)
			if pkt == nil {
				return
			}
			view := pkt.ToView()
			data := append([]byte(nil), view.AsSlice()...)
			view.Release()
			pkt.DecRef()
			if g.via.IsValid() {
				if !validInner(data) {
					continue
				}
				data = envelope(data, g.via, addr(data, 16), reply)
			}
			select {
			case send <- data:
			case <-ctx.Done():
				return
			}
		}
	}()
	return g, nil
}
func (g *gateway) proxy(proto string, id stack.TransportEndpointID, in net.Conn) {
	defer func() { in.Close(); <-g.slots }()
	dst := netip.AddrFrom4(id.LocalAddress.As4())
	if !g.rule.Allows(strings.TrimSuffix(proto, "4"), id.LocalPort) || !g.prefix.Contains(dst) || dst == g.source || !g.allowed[netip.AddrFrom4(id.RemoteAddress.As4())] {
		return
	}
	src, e := localSource(g.prefix)
	if e != nil || src != g.source {
		return
	}
	addrs, e := net.InterfaceAddrs()
	if e != nil {
		return
	}
	for _, a := range addrs {
		if p, err := netip.ParsePrefix(a.String()); err == nil && p.Addr() == dst {
			return
		}
	}
	d := net.Dialer{Timeout: 6 * time.Second, LocalAddr: &net.TCPAddr{IP: src.AsSlice()}}
	if proto == "udp4" {
		d.LocalAddr = &net.UDPAddr{IP: src.AsSlice()}
	}
	out, e := d.DialContext(g.ctx, proto, fmt.Sprintf("%s:%d", dst, id.LocalPort))
	if e != nil {
		return
	}
	defer out.Close()
	stop := context.AfterFunc(g.ctx, func() { in.Close(); out.Close() })
	defer stop()
	relay := func(to, from net.Conn) {
		buf := make([]byte, 65535)
		for {
			ttl := 5 * time.Minute
			if proto == "udp4" {
				ttl = 60 * time.Second
			}
			from.SetReadDeadline(time.Now().Add(ttl))
			n, e := from.Read(buf)
			if n > 0 {
				if from == out {
					g.seen.add(dst)
				}
				to.SetWriteDeadline(time.Now().Add(30 * time.Second))
				if _, err := to.Write(buf[:n]); err != nil {
					return
				}
			}
			if e != nil {
				return
			}
		}
	}
	go func() {
		relay(out, in)
		if t, ok := out.(*net.TCPConn); ok {
			t.CloseWrite()
		} else {
			out.Close()
		}
	}()
	relay(in, out)
}
