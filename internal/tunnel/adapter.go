package tunnel

import (
	"errors"
	"fmt"
	"net"
	"net/netip"
)

func AdapterName(n int) string {
	if n != 0 {
		return fmt.Sprintf("NetDock-%d", n)
	}
	return "NetDock"
}
func checkSubnet(c Config) error {
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return err
	}
	bits := 30
	if c.Mesh {
		bits = c.Bits
	}
	subnet := netip.PrefixFrom(c.Local, bits).Masked()
	for _, a := range addrs {
		if p, e := netip.ParsePrefix(a.String()); e == nil && p.Overlaps(subnet) {
			return errors.New("虚拟网络 与已有网卡网段重叠，已取消创建")
		}
	}
	return nil
}
