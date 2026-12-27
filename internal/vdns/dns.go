package vdns

import (
	"encoding/binary"
	"fmt"
	"golang.org/x/net/dns/dnsmessage"
	"io"
	"net"
	"net/netip"
	"netdock/internal/dnsname"
	"strings"
	"sync"
	"time"
)

const Address = "127.77.53.53:53"

func ValidLabel(s string) bool { return dnsname.ValidLabel(s) }

type Zone struct {
	mu      sync.RWMutex
	rooms   map[int]map[string]string
	records map[string]string
	routes  map[int][]Subnet
}

var Local Zone

func (z *Zone) Update(id int, ips []string, names map[string]string) {
	z.mu.Lock()
	defer z.mu.Unlock()
	if z.rooms == nil {
		z.rooms = map[int]map[string]string{}
	}
	delete(z.rooms, id)
	if len(ips) > 0 {
		m := map[string]string{}
		for _, ip := range ips {
			a, e := netip.ParseAddr(ip)
			if e != nil || !a.Is4() || !a.IsPrivate() {
				continue
			}
			m[fmt.Sprintf("node-%d", a.As4()[3])] = ip
			n := strings.ToLower(strings.TrimSpace(names[ip]))
			if !ValidLabel(n) {
				continue
			}
			if _, ok := m[n]; ok {
				m[n] = ""
			} else {
				m[n] = ip
			}
		}
		z.rooms[id] = m
	}
	z.records = map[string]string{}
	for room, m := range z.rooms {
		for k, v := range m {
			z.records[fmt.Sprintf("%s.n%d.netdock", k, room)] = v
			alias := k + ".netdock"
			if _, ok := z.records[alias]; ok {
				z.records[alias] = ""
			} else {
				z.records[alias] = v
			}
		}
	}
}
func (z *Zone) Names(id int) map[string]string {
	z.mu.RLock()
	defer z.mu.RUnlock()
	out := map[string]string{}
	for n, ip := range z.rooms[id] {
		if ip == "" {
			continue
		}
		if out[ip] != "" && dnsname.IsReserved(n) {
			continue
		}
		name := n + ".netdock"
		if z.records[name] != ip {
			name = fmt.Sprintf("%s.n%d.netdock", n, id)
		}
		out[ip] = name
	}
	return out
}
func (z *Zone) answer(b []byte) []byte {
	var p dnsmessage.Parser
	h, e := p.Start(b)
	if e != nil || h.Response || h.OpCode != 0 {
		return nil
	}
	q, e := p.Question()
	if e != nil || q.Class != dnsmessage.ClassINET {
		return nil
	}
	if _, e = p.Question(); e != dnsmessage.ErrSectionDone {
		return nil
	}
	name := strings.TrimSuffix(strings.ToLower(q.Name.String()), ".")
	z.mu.RLock()
	ip := z.records[name]
	if ip == "" {
		ip = z.lookupSubnet(name)
	}
	z.mu.RUnlock()
	r := dnsmessage.Message{Header: dnsmessage.Header{ID: h.ID, Response: true, Authoritative: true, RecursionDesired: h.RecursionDesired}, Questions: []dnsmessage.Question{q}}
	if !strings.HasSuffix(name, ".netdock") {
		r.RCode = dnsmessage.RCodeRefused
	} else if ip == "" {
		r.RCode = dnsmessage.RCodeNameError
	} else if q.Type == dnsmessage.TypeA || q.Type == dnsmessage.TypeALL {
		a, _ := netip.ParseAddr(ip)
		r.Answers = []dnsmessage.Resource{{Header: dnsmessage.ResourceHeader{Name: q.Name, Type: dnsmessage.TypeA, Class: q.Class, TTL: 5}, Body: &dnsmessage.AResource{A: a.As4()}}}
	}
	data, _ := r.Pack()
	return data
}
func (z *Zone) Start() (func(), error) {
	u, e := net.ListenPacket("udp4", Address)
	if e != nil {
		return nil, e
	}
	l, e := net.Listen("tcp4", Address)
	if e != nil {
		u.Close()
		return nil, e
	}
	go func() {
		buf := make([]byte, 4096)
		for {
			n, a, e := u.ReadFrom(buf)
			if e != nil {
				return
			}
			if r := z.answer(buf[:n]); r != nil {
				u.WriteTo(r, a)
			}
		}
	}()
	slots := make(chan struct{}, 32)
	go func() {
		for {
			c, e := l.Accept()
			if e != nil {
				return
			}
			select {
			case slots <- struct{}{}:
				go func() {
					defer func() { <-slots; c.Close() }()
					c.SetDeadline(time.Now().Add(3 * time.Second))
					var n uint16
					if binary.Read(c, binary.BigEndian, &n) != nil || n > 4096 {
						return
					}
					buf := make([]byte, n)
					if _, e := io.ReadFull(c, buf); e != nil {
						return
					}
					r := z.answer(buf)
					if r != nil {
						binary.Write(c, binary.BigEndian, uint16(len(r)))
						c.Write(r)
					}
				}()
			default:
				c.Close()
			}
		}
	}()
	return func() { l.Close(); u.Close() }, nil
}
