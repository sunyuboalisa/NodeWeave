package tunnel

import (
	"fmt"
	"golang.zx2c4.com/wireguard/tun"
	"net"
	"net/netip"
	"os/exec"
	"sync"
)

type PlatformDriver struct{}

var opening sync.Mutex

func (PlatformDriver) Open(c Config) (Session, error) {
	opening.Lock()
	defer opening.Unlock()
	if err := checkSubnet(c); err != nil {
		return nil, err
	}
	name := AdapterName(c.Room)
	if _, err := net.InterfaceByName(name); err == nil {
		return nil, fmt.Errorf("%s 已存在", name)
	}
	t, e := tun.CreateTUN(name, 1420)
	if e != nil {
		return nil, fmt.Errorf("创建 TUN 失败: %w", e)
	}
	bits := 30
	if c.Mesh {
		bits = c.Bits
	}
	for _, args := range [][]string{{"addr", "add", netip.PrefixFrom(c.Local, bits).String(), "dev", name}, {"link", "set", "dev", name, "up"}} {
		if out, err := exec.Command("/usr/sbin/ip", args...).CombinedOutput(); err != nil {
			t.Close()
			return nil, fmt.Errorf("配置 %s: %w %s", name, err, out)
		}
	}
	return openWire(t, c)
}
