package tunnel

import (
	"errors"
	"fmt"
	"golang.zx2c4.com/wireguard/conn"
	"golang.zx2c4.com/wireguard/device"
	"golang.zx2c4.com/wireguard/tun"
	"strconv"
	"strings"
)

type wireSession struct {
	*device.Device
	router *routedTun
}

func (s wireSession) LastHandshake() (int64, error) {
	// IPC snapshots contain secrets. Return only the timestamp.
	snapshot, e := s.IpcGet()
	if e != nil {
		return 0, errors.New("读取握手状态失败")
	}
	for _, line := range strings.Split(snapshot, "\n") {
		if v, ok := strings.CutPrefix(line, "last_handshake_time_sec="); ok {
			return strconv.ParseInt(v, 10, 64)
		}
	}
	return 0, nil
}

// openWire takes ownership of the adapter, including on failure.
func openWire(t tun.Device, c Config) (wireSession, error) {
	var router *routedTun
	if c.Room > 0 {
		router = wrapTun(t, c.Local)
		t = router
	}
	d := device.NewDevice(t, conn.NewDefaultBind(), device.NewLogger(device.LogLevelSilent, ""))
	cfg := fmt.Sprintf("private_key=%x\nlisten_port=%d\npublic_key=%x\nallowed_ip=%s/32\n", c.private, c.Port, c.remote, c.Peer)
	if c.Mesh {
		cfg = fmt.Sprintf("private_key=%x\nlisten_port=%d\n", c.private, c.Port) + peerConfig(c.Peers)
	} else if c.Endpoint.IsValid() {
		cfg += fmt.Sprintf("endpoint=%s\npersistent_keepalive_interval=25\n", c.Endpoint)
	}
	if err := d.IpcSet(cfg); err != nil {
		d.Close()
		return wireSession{}, errors.New("WireGuard 配置失败，请检查公钥和 UDP 端口占用")
	}
	if err := d.Up(); err != nil {
		d.Close()
		return wireSession{}, fmt.Errorf("启动隧道失败: %w", err)
	}
	return wireSession{d, router}, nil
}

// Send through the exact socket used for WireGuard handshakes and transport.
func (w wireSession) probe(address, challenge string) error {
	b := w.Bind()
	endpoint, e := b.ParseEndpoint(address)
	if e != nil {
		return e
	}
	return b.Send([][]byte{[]byte("ND01" + challenge)}, endpoint)
}
func (s *Service) Probe(address, challenge string) error {
	if len(challenge) != 43 {
		return errors.New("协调端未启用 UDP 地址探测")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if w, ok := s.live.(wireSession); ok {
		return w.probe(address, challenge)
	}
	return errors.New("隧道未就绪")
}
