package tunnel

import (
	"encoding/json"
	"fmt"
	"net/netip"
	"os/exec"
)

func systemRoute(id int, p netip.Prefix, on bool) error {
	const ip = "/usr/sbin/ip"
	op := "del"
	if on {
		op = "add"
	}
	if out, e := exec.Command(ip, "route", op, p.String(), "dev", AdapterName(id), "metric", "53121").CombinedOutput(); e != nil {
		return fmt.Errorf("路由操作失败: %w %s", e, out)
	}
	return nil
}
func occupied() ([]netip.Prefix, error) {
	const ip = "/usr/sbin/ip"
	var out []netip.Prefix
	data, e := exec.Command(ip, "-j", "-4", "route", "show", "table", "all").Output()
	if e != nil {
		return nil, e
	}
	var rows []struct{ Dst string }
	if e = json.Unmarshal(data, &rows); e != nil {
		return nil, e
	}
	for _, row := range rows {
		n, e := netip.ParsePrefix(row.Dst)
		if e != nil {
			if a, err := netip.ParseAddr(row.Dst); err == nil {
				n = netip.PrefixFrom(a, 32)
			}
		}
		out = append(out, n)
	}
	return out, nil
}
