package tunnel

import (
	"encoding/binary"
	"errors"
	"hash/fnv"
	"net/netip"
	"netdock/internal/control"
	"slices"
)

func (s *Service) ActiveRoutes() []control.Offer {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.routes)
}

func accessPrefix(o control.Offer) netip.Prefix {
	if o.Mapping != "" {
		return netip.MustParsePrefix(o.Mapping)
	}
	return netip.MustParsePrefix(o.CIDR)
}

func choosePrefix(real netip.Prefix, manual, key string, blocked []netip.Prefix) (netip.Prefix, error) {
	free := func(p netip.Prefix) bool {
		for _, b := range blocked {
			if b.Bits() > 0 && b.Overlaps(p) {
				return false
			}
		}
		return true
	}
	if manual != "" {
		p, e := control.ParseRoute(manual)
		if e != nil || p.Bits() != real.Bits() {
			return netip.Prefix{}, errors.New("映射必须是与目标前缀长度相同的私有 IPv4 网段")
		}
		if !free(p) {
			return netip.Prefix{}, errors.New("映射与已有路由或保留地址冲突")
		}
		return p, nil
	}
	if free(real) {
		return real, nil
	}
	h := fnv.New32a()
	h.Write([]byte(key + real.String()))
	for _, pool := range []string{"10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16"} {
		block := netip.MustParsePrefix(pool)
		base := binary.BigEndian.Uint32(block.Addr().AsSlice())
		bits := min(24, real.Bits())
		count := uint32(1) << (bits - block.Bits())
		for i := uint32(0); i < count; i++ {
			v := base + ((h.Sum32()+i)%count)<<(32-bits)
			if real.Bits() == 32 {
				v += 1 + h.Sum32()%254
			}
			var b [4]byte
			binary.BigEndian.PutUint32(b[:], v)
			p := netip.PrefixFrom(netip.AddrFrom4(b), real.Bits())
			if free(p) {
				return p, nil
			}
		}
	}
	return netip.Prefix{}, errors.New("未找到可用映射，请手动指定")
}

type mapping struct {
	real, alias netip.Prefix
	peer        netip.Addr
}

func (r *routedTun) setMappings(routes []control.Offer) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.maps = nil
	for _, o := range routes {
		if o.Mapping != "" {
			r.maps = append(r.maps, mapping{netip.MustParsePrefix(o.CIDR), accessPrefix(o), netip.MustParseAddr(o.IP)})
		}
	}
}

func translate(a netip.Addr, p netip.Prefix) netip.Addr {
	v := binary.BigEndian.Uint32(a.AsSlice())&(^uint32(0)>>p.Bits()) | binary.BigEndian.Uint32(p.Addr().AsSlice())
	var b [4]byte
	binary.BigEndian.PutUint32(b[:], v)
	return netip.AddrFrom4(b)
}

// Each mapped flow travels inside an authenticated peer-to-peer IPv4 packet.
// Distinct protocol numbers keep requests separate from gateway replies.
const (
	request = 253
	reply   = 254
)

func addr(p []byte, i int) netip.Addr { return netip.AddrFrom4([4]byte(p[i : i+4])) }
func checksum(p []byte, sum uint32) uint16 {
	for len(p) >= 2 {
		sum += uint32(binary.BigEndian.Uint16(p))
		p = p[2:]
	}
	if len(p) > 0 {
		sum += uint32(p[0]) << 8
	}
	for sum > 65535 {
		sum = sum>>16 + sum&65535
	}
	return ^uint16(sum)
}
func validInner(p []byte) bool {
	if len(p) < 20 || p[0]>>4 != 4 || int(binary.BigEndian.Uint16(p[2:])) != len(p) || binary.BigEndian.Uint16(p[6:])&0x3fff != 0 {
		return false
	}
	h := int(p[0]&15) * 4
	return h >= 20 && ((p[9] == 6 && len(p) >= h+20) || (p[9] == 17 && len(p) >= h+8))
}
func rewrite(p []byte, offset int, a netip.Addr) {
	copy(p[offset:], a.AsSlice())
	h := int(p[0]&15) * 4
	p[10], p[11] = 0, 0
	binary.BigEndian.PutUint16(p[10:], checksum(p[:h], 0))
	t := p[h:]
	i := 16
	if p[9] == 17 {
		i = 6
	}
	t[i], t[i+1] = 0, 0
	c := checksum(t, uint32(^checksum(p[12:20], 0))+uint32(len(t))+uint32(p[9]))
	if c == 0 && i == 6 {
		c = 65535
	}
	binary.BigEndian.PutUint16(t[i:], c)
}
func envelope(inner []byte, src, dst netip.Addr, proto byte) []byte {
	b := make([]byte, 20+len(inner))
	b[0] = 0x45
	b[8] = 64
	b[9] = proto
	binary.BigEndian.PutUint16(b[2:], uint16(len(b)))
	copy(b[12:], src.AsSlice())
	copy(b[16:], dst.AsSlice())
	binary.BigEndian.PutUint16(b[10:], checksum(b[:20], 0))
	copy(b[20:], inner)
	return b
}
func (r *routedTun) outbound(p []byte) []byte {
	if len(p) < 20 || p[0]>>4 != 4 {
		return p
	}
	if p[9] == request || p[9] == reply {
		return nil
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	for _, m := range r.maps {
		dst := addr(p, 16)
		if m.alias.Contains(dst) {
			if !validInner(p) || addr(p, 12) != r.local || len(p) > 65515 {
				return nil
			}
			rewrite(p, 16, translate(dst, m.real))
			return envelope(p, r.local, m.peer, request)
		}
	}
	return p
}
func (r *routedTun) inbound(p []byte) []byte {
	if len(p) < 40 || p[0] != 0x45 || addr(p, 16) != r.local || !validInner(p[20:]) {
		return nil
	}
	peer := addr(p, 12)
	inner := p[20:]
	r.mu.RLock()
	defer r.mu.RUnlock()
	if p[9] == request && addr(inner, 12) == peer {
		for _, g := range r.gateways {
			if g.via.IsValid() {
				g.feed(inner, addr(inner, 16))
			}
		}
	} else if p[9] == reply && addr(inner, 16) == r.local {
		src := addr(inner, 12)
		for _, m := range r.maps {
			if m.peer == peer && m.real.Contains(src) {
				rewrite(inner, 12, translate(src, m.alias))
				return inner
			}
		}
	}
	return nil
}
