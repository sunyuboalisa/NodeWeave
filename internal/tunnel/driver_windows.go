package tunnel

import (
	"errors"
	"fmt"
	"golang.org/x/sys/windows"
	"golang.zx2c4.com/wireguard/tun"
	"golang.zx2c4.com/wireguard/windows/tunnel/winipcfg"

	"net/netip"
)

type WindowsDriver struct{}

type PlatformDriver = WindowsDriver

func (WindowsDriver) Open(c Config) (Session, error) {
	if !windows.GetCurrentProcessToken().IsElevated() {
		return nil, errors.New("后台服务没有创建虚拟网卡的权限，请重新安装服务")
	}
	if err := checkSubnet(c); err != nil {
		return nil, err
	}
	bits := 30
	if c.Mesh {
		bits = c.Bits
	}
	t, err := tun.CreateTUN(AdapterName(c.Room), 1420)
	if err != nil {
		return nil, fmt.Errorf("创建 Wintun 网卡失败，请检查 wintun.dll 和权限: %w", err)
	}
	luid := winipcfg.LUID(t.(*tun.NativeTun).LUID())
	if err = luid.AddIPAddress(netip.PrefixFrom(c.Local, bits)); err != nil {
		t.Close()
		return nil, fmt.Errorf("分配虚拟地址失败: %w", err)
	}
	return openWire(t, c)
}
