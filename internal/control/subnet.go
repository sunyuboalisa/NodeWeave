package control

import (
	"errors"
	"fmt"
	"net/netip"
)

func DefaultCIDR(id int) string { return fmt.Sprintf("10.66.%d.0/24", id) }
func ParseSubnet(s string) (netip.Prefix, error) {
	p, e := netip.ParsePrefix(s)
	if e != nil || !p.Addr().Is4() || !p.Addr().IsPrivate() || p.Bits() < 16 || p.Bits() > 30 {
		return netip.Prefix{}, errors.New("请输入 /16 至 /30 的私有 IPv4 网段")
	}
	if p != p.Masked() {
		return netip.Prefix{}, fmt.Errorf("请使用网络地址 %s", p.Masked())
	}
	return p, nil
}
func (m Room) Subnet() netip.Prefix {
	if m.CIDR == "" {
		return netip.MustParsePrefix(DefaultCIDR(m.ID))
	}
	return netip.MustParsePrefix(m.CIDR)
}
func (m Room) Capacity(n int) int { return min(n, (1<<(32-m.Subnet().Bits()))-2) }
func (m Room) Address(slot int) string {
	a := m.Subnet().Addr().As4()
	a[3] += byte(slot)
	return netip.AddrFrom4(a).String()
}
