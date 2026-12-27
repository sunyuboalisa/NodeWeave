package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/netip"
	"netdock/internal/control"
	"os"
	"path/filepath"
	"strings"
)

type config struct {
	Creation    control.CreationPolicy `json:"creation"`
	ListenIP    string                 `json:"listenIP"`
	AdvertiseIP string                 `json:"advertiseIP"`
	Port        uint16                 `json:"port"`
	Nodes       int                    `json:"nodes"`
	DataDir     string                 `json:"dataDir"`
}

func readConfig(path string) (config, error) {
	var c config
	raw, e := os.ReadFile(path)
	if e != nil {
		return c, e
	}
	dec := json.NewDecoder(bytes.NewReader(bytes.TrimPrefix(raw, []byte{0xef, 0xbb, 0xbf})))
	dec.DisallowUnknownFields()
	if e = dec.Decode(&c); e != nil {
		return c, fmt.Errorf("%s 配置错误: %w", path, e)
	}
	if dec.Decode(new(any)) != io.EOF {
		return c, errors.New("配置文件只允许一个 JSON 对象")
	}
	ip, e := netip.ParseAddr(c.ListenIP)
	if e != nil || !ip.Is4() || !(ip.IsUnspecified() || ip.IsGlobalUnicast() || ip.IsLoopback()) {
		return c, errors.New("listenIP 请填写本机 IPv4 或 0.0.0.0")
	}
	adv, e := netip.ParseAddr(c.AdvertiseIP)
	if e != nil || !adv.Is4() || !adv.IsGlobalUnicast() {
		return c, errors.New("advertiseIP 请填写客户端可达的 IPv4")
	}
	if c.Port == 0 || c.Nodes < 2 || c.Nodes > 254 || strings.TrimSpace(c.DataDir) == "" {
		return c, errors.New("port 需为 1–65535，nodes 需为 2–254，dataDir 不能为空")
	}
	if !filepath.IsAbs(c.DataDir) {
		c.DataDir = filepath.Join(filepath.Dir(path), c.DataDir)
	}
	return c, nil
}

func (c config) address() string { return fmt.Sprintf("%s:%d", c.AdvertiseIP, c.Port) }
func (c config) compatible(address string, n int) error {
	if c.address() != address || n != c.Nodes {
		return fmt.Errorf("已有网络使用 %s、%d 个名额。请恢复配置，或为新网络指定未使用的 dataDir 并重新分发邀请。旧文件已保留", address, n)
	}
	return nil
}
