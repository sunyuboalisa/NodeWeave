package tunnel

import (
	"context"
	"gvisor.dev/gvisor/pkg/buffer"
	"gvisor.dev/gvisor/pkg/tcpip"
	"gvisor.dev/gvisor/pkg/tcpip/adapters/gonet"
	"gvisor.dev/gvisor/pkg/tcpip/header"
	"gvisor.dev/gvisor/pkg/tcpip/link/channel"
	"gvisor.dev/gvisor/pkg/tcpip/network/ipv4"
	"gvisor.dev/gvisor/pkg/tcpip/stack"
	"gvisor.dev/gvisor/pkg/tcpip/transport/tcp"
	"gvisor.dev/gvisor/pkg/tcpip/transport/udp"
	"net"
	"net/netip"
	"netdock/internal/control"
	"os"
	"testing"
	"time"
)

// Run only in the disposable veth namespace created by packaging/linux/test-gateway.sh.
func TestIsolatedGateway(t *testing.T) {
	if os.Getenv("NETDOCK_VETH_TEST") != "1" {
		t.Skip()
	}
	if _, e := net.InterfaceByName("ndtest"); e != nil {
		t.Fatal(e)
	}
	client := netip.MustParseAddr("10.66.1.2")
	server := netip.MustParseAddr("192.168.88.2")
	for _, mode := range []string{"denied", "port", "allowed", "host", "mapped", "mapped-denied"} {
		authorized := mode == "mapped" || mode == "allowed" || mode == "host"
		t.Run(mode, func(t *testing.T) {
			back := make(chan []byte, 16)
			mapped := mode == "mapped" || mode == "mapped-denied"
			via := netip.Addr{}
			if mapped {
				via = netip.MustParseAddr("10.66.1.3")
			}
			g, e := newGateway(netip.MustParsePrefix("192.168.88.0/24"), netip.MustParseAddr("192.168.88.1"), map[netip.Addr]bool{client: mode != "denied" && mode != "mapped-denied"}, back, via)
			if e != nil {
				t.Fatal(e)
			}
			g.rule = control.Share{Protocol: "both", Ports: "33333"}
			if mode == "port" {
				g.rule.Ports = "33334"
			}
			if mode == "host" {
				g.prefix = netip.MustParsePrefix("192.168.88.2/32")
			}
			defer (&routedTun{gateways: []*gateway{g}}).swap(nil)
			router := &routedTun{local: client, maps: []mapping{{g.prefix, netip.MustParsePrefix("10.200.1.0/24"), via}}}
			remote := &routedTun{local: via, gateways: []*gateway{g}}
			target := server
			if mapped {
				target = netip.MustParseAddr("10.200.1.2")
			}
			s := stack.New(stack.Options{NetworkProtocols: []stack.NetworkProtocolFactory{ipv4.NewProtocol}, TransportProtocols: []stack.TransportProtocolFactory{tcp.NewProtocol, udp.NewProtocol}})
			defer s.Close()
			l := channel.New(64, 1420, "")
			defer l.Close()
			if x := s.CreateNIC(1, l); x != nil {
				t.Fatal(x)
			}
			if x := s.AddProtocolAddress(1, tcpip.ProtocolAddress{Protocol: ipv4.ProtocolNumber, AddressWithPrefix: tcpip.AddrFrom4(client.As4()).WithPrefix()}, stack.AddressProperties{}); x != nil {
				t.Fatal(x)
			}
			s.AddRoute(tcpip.Route{Destination: header.IPv4EmptySubnet, NIC: 1})
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			go func() {
				for {
					p := l.ReadContext(ctx)
					if p == nil {
						return
					}
					v := p.ToView()
					if mapped {
						remote.inbound(router.outbound(v.AsSlice()))
					} else {
						g.feed(v.AsSlice(), server)
					}
					v.Release()
					p.DecRef()
				}
			}()
			go func() {
				for {
					select {
					case <-ctx.Done():
						return
					case b := <-back:
						if mapped {
							b = router.inbound(b)
							if b == nil {
								continue
							}
						}
						p := stack.NewPacketBuffer(stack.PacketBufferOptions{Payload: buffer.MakeWithData(b)})
						l.InjectInbound(ipv4.ProtocolNumber, p)
						p.DecRef()
					}
				}
			}()
			addr := tcpip.FullAddress{Addr: tcpip.AddrFrom4(target.As4()), Port: 33333}
			for _, proto := range []string{"udp", "tcp"} {
				timeout := 2 * time.Second
				if !authorized {
					timeout = 350 * time.Millisecond
				}
				cctx, done := context.WithTimeout(ctx, timeout)
				defer done()
				var c net.Conn
				if proto == "tcp" {
					c, e = gonet.DialContextTCP(cctx, s, addr, ipv4.ProtocolNumber)
				} else {
					c, e = gonet.DialUDP(s, nil, &addr, ipv4.ProtocolNumber)
				}
				if e != nil {
					if !authorized && proto == "tcp" {
						continue
					}
					t.Fatal(proto, e)
				}
				c.SetDeadline(time.Now().Add(timeout))
				if _, e = c.Write([]byte("probe")); e != nil {
					t.Fatal(proto, e)
				}
				b := make([]byte, 8)
				n, err := c.Read(b)
				c.Close()
				if (err == nil && string(b[:n]) == "probe") != authorized {
					t.Fatal(proto, n, err)
				}
			}
		})
	}
}
