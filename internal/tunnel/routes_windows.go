package tunnel

import (
	"golang.org/x/sys/windows"
	"golang.zx2c4.com/wireguard/windows/tunnel/winipcfg"
	"net"
	"net/netip"
)

func systemRoute(id int, p netip.Prefix, on bool) error {
	nic, e := net.InterfaceByName(AdapterName(id))
	if e != nil {
		return e
	}
	luid, e := winipcfg.LUIDFromIndex(uint32(nic.Index))
	if e != nil {
		return e
	}
	if !on {
		return luid.DeleteRoute(p, netip.IPv4Unspecified())
	}
	return luid.AddRoute(p, netip.IPv4Unspecified(), 5)
}
func occupied() ([]netip.Prefix, error) {
	var out []netip.Prefix
	rows, e := winipcfg.GetIPForwardTable2(windows.AF_INET)
	if e != nil {
		return nil, e
	}
	for _, row := range rows {
		n := row.DestinationPrefix.Prefix()
		out = append(out, n)
	}
	return out, nil
}
