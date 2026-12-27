package tunnel

import (
	"crypto/ecdh"
	"encoding/base64"
	"errors"
	"fmt"
	"net/netip"
	"netdock/internal/control"
	"reflect"
	"strconv"
	"strings"
)

type Peer struct {
	IP, Key, Endpoint string
	Handshake         int64
	Rx, Tx            uint64
	Measured          bool
}
type MeshSession interface {
	Session
	Reconfigure([]Peer, []Peer) error
	reporter
}

func FromKey(driver Driver, k *ecdh.PrivateKey) *Service {
	return &Service{driver: driver, key: k, state: State{PublicKey: base64.StdEncoding.EncodeToString(k.PublicKey().Bytes())}}
}
func (s *Service) Apply(snapshot control.Snapshot) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	local, e := netip.ParseAddr(snapshot.Local)
	if e != nil || snapshot.RoomID < 0 || snapshot.RoomID > 254 {
		return errors.New("虚拟网络编号或地址无效")
	}
	if snapshot.CIDR == "" {
		snapshot.CIDR = control.DefaultCIDR(snapshot.RoomID)
	}
	block, err := control.ParseSubnet(snapshot.CIDR)
	if err != nil {
		return err
	}
	if snapshot.RoomID == 0 && snapshot.CIDR != control.DefaultCIDR(0) || snapshot.RoomID != 0 && block.Overlaps(netip.MustParsePrefix(control.DefaultCIDR(0))) {
		return errors.New("虚拟网段与旧版网络冲突")
	}
	valid := func(a netip.Addr) bool { return block.Contains(a) && a != block.Addr() && block.Contains(a.Next()) }
	if !valid(local) {
		return errors.New("无效的虚拟 IP")
	}
	used := map[string]bool{snapshot.Local: true, s.state.PublicKey: true}
	peers := []Peer{}
	for _, n := range snapshot.Peers {
		ip, e := netip.ParseAddr(n.IP)
		if e != nil || !valid(ip) || used[n.IP] || used[n.Key] {
			return errors.New("节点地址或公钥重复或无效")
		}
		if _, e = s.config(Request{Role: "join", PeerKey: n.Key, Endpoint: n.Endpoint}); e != nil {
			return e
		}
		ep, _ := netip.ParseAddrPort(n.Endpoint)
		if block.Contains(ep.Addr()) || n.Endpoint != ep.String() {
			return errors.New("节点物理地址与虚拟网段冲突")
		}
		used[n.IP] = true
		used[n.Key] = true
		peers = append(peers, Peer{IP: n.IP, Key: n.Key, Endpoint: n.Endpoint})
	}
	if s.live != nil {
		d, ok := s.live.(MeshSession)
		if !ok || !s.state.Mesh || s.state.LocalIP != snapshot.Local || s.state.CIDR != snapshot.CIDR {
			return errors.New("请先停止现有隧道")
		}
		if reflect.DeepEqual(s.state.Peers, peers) {
			s.state.Links = snapshot.Links
			return nil
		}
		if e = d.Reconfigure(s.state.Peers, peers); e != nil {
			s.live.Close()
			s.live = nil
			s.routes = nil
			s.state = State{PublicKey: s.state.PublicKey}
			return e
		}
	} else {
		d, e := s.driver.Open(Config{Local: local, Room: snapshot.RoomID, Bits: block.Bits(), Port: 51820 + uint16(snapshot.RoomID), private: s.key.Bytes(), Mesh: true, Peers: peers})
		if e != nil {
			return e
		}
		s.live = d
	}
	s.state = State{CIDR: snapshot.CIDR, Links: snapshot.Links, PublicKey: s.state.PublicKey, Running: true, LocalIP: snapshot.Local, Mesh: true, Peers: peers}
	return nil
}
func peerConfig(peers []Peer) string {
	var b strings.Builder
	b.WriteString("replace_peers=true\n")
	for _, p := range peers {
		raw, _ := base64.StdEncoding.DecodeString(p.Key)
		fmt.Fprintf(&b, "public_key=%x\nallowed_ip=%s/32\nendpoint=%s\npersistent_keepalive_interval=25\n", raw, p.IP, p.Endpoint)
	}
	return b.String()
}
func peerDelta(old, next []Peer) string {
	before := map[string]Peer{}
	after := map[string]Peer{}
	for _, p := range old {
		before[p.Key] = p
	}
	for _, p := range next {
		after[p.Key] = p
	}
	var b strings.Builder
	for _, p := range old {
		if n, ok := after[p.Key]; !ok || n.IP != p.IP {
			raw, _ := base64.StdEncoding.DecodeString(p.Key)
			fmt.Fprintf(&b, "public_key=%x\nremove=true\n", raw)
		}
	}
	for _, p := range next {
		prev, ok := before[p.Key]
		if ok && prev.Endpoint == p.Endpoint && prev.IP == p.IP {
			continue
		}
		raw, _ := base64.StdEncoding.DecodeString(p.Key)
		fmt.Fprintf(&b, "public_key=%x\n", raw)
		if !ok || prev.IP != p.IP {
			fmt.Fprintf(&b, "allowed_ip=%s/32\n", p.IP)
		}
		fmt.Fprintf(&b, "endpoint=%s\npersistent_keepalive_interval=25\n", p.Endpoint)
	}
	return b.String()
}
func (w wireSession) Reconfigure(old, p []Peer) error {
	delta := peerDelta(old, p)
	if delta != "" && w.IpcSet(delta) != nil {
		return errors.New("更新节点失败")
	}
	return nil
}

type traffic struct {
	handshake int64
	endpoint  string
	rx, tx    uint64
}

// Parse only per-peer fields. The device-level private key never leaves this layer.
func parseTraffic(raw string) map[string]traffic {
	out := map[string]traffic{}
	key := ""
	for _, line := range strings.Split(raw, "\n") {
		name, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		if name == "public_key" {
			key = value
			continue
		}
		if key == "" {
			continue
		}
		t := out[key]
		switch name {
		case "endpoint":
			t.endpoint = value
		case "last_handshake_time_sec":
			t.handshake, _ = strconv.ParseInt(value, 10, 64)
		case "rx_bytes":
			t.rx, _ = strconv.ParseUint(value, 10, 64)
		case "tx_bytes":
			t.tx, _ = strconv.ParseUint(value, 10, 64)
		default:
			continue
		}
		out[key] = t
	}
	return out
}
func (w wireSession) Traffic() (map[string]traffic, error) {
	raw, e := w.IpcGet()
	if e != nil {
		return nil, errors.New("读取节点统计失败")
	}
	return parseTraffic(raw), nil
}

type reporter interface {
	Traffic() (map[string]traffic, error)
}

func meshState(st State, d reporter) (State, error) {
	stats, e := d.Traffic()
	if e != nil {
		return st, e
	}
	st.Peers = append([]Peer{}, st.Peers...)
	for i, p := range st.Peers {
		b, _ := base64.StdEncoding.DecodeString(p.Key)
		t, ok := stats[fmt.Sprintf("%x", b)]
		if !ok {
			continue
		}
		if t.endpoint != "" {
			st.Peers[i].Endpoint = t.endpoint
		}
		st.Peers[i].Handshake = t.handshake
		st.Peers[i].Rx = t.rx
		st.Peers[i].Tx = t.tx
		st.Peers[i].Measured = true
	}
	if !st.Mesh && len(st.Peers) == 1 {
		st.Handshake = st.Peers[0].Handshake
	}
	return st, nil
}
