package control

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/netip"
	"slices"
	"strconv"
	"strings"
)

type Share struct {
	CIDR            string
	Members         []string
	Protocol, Ports string
}
type Offer struct{ CIDR, Key, IP, Protocol, Ports, Mapping string }

// Authorized permits a narrower destination without changing gateway identity or policy.
func (o Offer) Authorized(offers []Offer) bool {
	p, err := ParseRoute(o.CIDR)
	if err != nil {
		return false
	}
	for _, a := range offers {
		q, e := ParseRoute(a.CIDR)
		a.CIDR = o.CIDR
		a.Mapping = o.Mapping
		if e == nil && a == o && q.Bits() <= p.Bits() && q.Contains(p.Addr()) {
			return true
		}
	}
	return false
}

type Plan struct {
	Shares       []Share
	Routes       []Offer
	PausedShares []Share
	PausedRoutes []Offer
}

// Paused rules belong to the local profile only.
func (p Plan) Enabled() Plan { return Plan{Shares: p.Shares, Routes: p.Routes} }

func ParseRoute(s string) (netip.Prefix, error) {
	p, e := netip.ParsePrefix(s)
	if e == nil && p.Addr().Is4() && p.Addr().IsPrivate() && p.Bits() == 32 {
		return p, nil
	}
	if e != nil || p.String() != s {
		return p, errors.New("请输入私有 IPv4 网段或单主机 /32")
	}
	return ParseSubnet(s)
}
func (s Share) Allows(proto string, port uint16) bool {
	if port == 0 || (s.Protocol != "both" && s.Protocol != proto) {
		return false
	}
	if s.Ports == "*" {
		return true
	}
	for _, v := range strings.Split(s.Ports, ",") {
		if v == strconv.Itoa(int(port)) {
			return true
		}
	}
	return false
}
func ValidateShares(list []Share, block netip.Prefix) error {
	if len(list) > 16 {
		return errors.New("每个网络最多 16 条共享规则")
	}
	raw, _ := json.Marshal(list)
	if len(raw) > 12288 {
		return errors.New("授权列表过长")
	}
	for i, s := range list {
		p, e := ParseRoute(s.CIDR)
		if e != nil {
			return e
		}
		if p.Overlaps(block) || len(s.Members) < 1 || len(s.Members) > 64 {
			return errors.New("请检查虚拟网段冲突并选择 1–64 个成员")
		}
		if s.Protocol != "both" && s.Protocol != "tcp" && s.Protocol != "udp" {
			return errors.New("请选择协议")
		}
		if s.Ports != "*" {
			if len(s.Ports) > 96 {
				return errors.New("端口列表过长")
			}
			for _, v := range strings.Split(s.Ports, ",") {
				n, e := strconv.Atoi(v)
				if e != nil || n < 1 || n > 65535 || strconv.Itoa(n) != v {
					return errors.New("端口应为 1–65535，多个用英文逗号分隔")
				}
			}
		}
		for j, k := range s.Members {
			b, e := base64.StdEncoding.Strict().DecodeString(k)
			if e != nil || len(b) != 32 || base64.StdEncoding.EncodeToString(b) != k || slices.Contains(s.Members[:j], k) {
				return errors.New("无效或重复的成员")
			}
			for _, other := range list[:i] {
				q, _ := ParseRoute(other.CIDR)
				if p.Overlaps(q) && slices.Contains(other.Members, k) {
					return errors.New("同一成员已有重叠的共享，请先移除旧规则")
				}
			}
		}
	}
	return nil
}
