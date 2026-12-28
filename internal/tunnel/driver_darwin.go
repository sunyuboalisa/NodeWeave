package tunnel

import (
	"fmt"
	"golang.zx2c4.com/wireguard/tun"
	"net"
	"net/netip"
	"os/exec"
	"strconv"
	"strings"
	"sync"
)

type PlatformDriver struct{}

var interfaces sync.Map
var opening sync.Mutex

func (PlatformDriver) Open(c Config) (Session, error) {
	opening.Lock()
	defer opening.Unlock()
	if err := checkSubnet(c); err != nil {
		return nil, err
	}
	t, e := tun.CreateTUN("utun", 1420)
	if e != nil {
		return nil, e
	}
	name, e := t.Name()
	if e != nil {
		t.Close()
		return nil, e
	}
	bits := 30
	if c.Mesh {
		bits = c.Bits
	}
	ip := c.Local.String()
	if out, e := exec.Command("/sbin/ifconfig", name, "inet", ip, ip, "netmask", net.IP(net.CIDRMask(bits, 32)).String(), "up").CombinedOutput(); e != nil {
		t.Close()
		return nil, fmt.Errorf("ifconfig: %w %s", e, out)
	}
	interfaces.Store(c.Room, name)
	if e = systemRoute(c.Room, netip.PrefixFrom(c.Local, bits).Masked(), true); e != nil {
		t.Close()
		return nil, e
	}
	return openWire(t, c)
}
func systemRoute(id int, p netip.Prefix, on bool) error {
	name, ok := interfaces.Load(id)
	if !ok {
		return fmt.Errorf("missing utun")
	}
	op := "delete"
	if on {
		op = "add"
	}
	if b, e := exec.Command("/sbin/route", "-n", op, "-net", p.String(), "-interface", name.(string)).CombinedOutput(); e != nil {
		return fmt.Errorf("route: %w %s", e, b)
	}
	return nil
}
func occupied() ([]netip.Prefix, error) {
	data, e := exec.Command("/usr/sbin/netstat", "-rn", "-f", "inet").Output()
	if e != nil {
		return nil, e
	}
	var out []netip.Prefix
	for _, line := range strings.Split(string(data), "\n") {
		f := strings.Fields(line)
		if len(f) < 3 || f[0] == "default" {
			continue
		}
		addr, bits, has := strings.Cut(f[0], "/")
		dots := strings.Count(addr, ".")
		if !has {
			bits = strconv.Itoa(8 * (dots + 1))
		}
		if dots <= 3 {
			if p, err := netip.ParsePrefix(addr + strings.Repeat(".0", 3-dots) + "/" + bits); err == nil {
				out = append(out, p)
			}
		}
	}
	return out, nil
}
