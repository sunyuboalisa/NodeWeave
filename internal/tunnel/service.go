package tunnel

import (
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"net/netip"
	"netdock/internal/control"
	"strings"
	"sync"
	"time"
)

type Request struct {
	Role     string
	PeerKey  string
	Endpoint string
}
type State struct {
	Domains           map[string]string
	DNS               map[string]string
	Routing           bool
	Offers            []control.Offer
	Plan              control.Plan
	ActiveRoutes      []control.Offer
	Hosts             []string
	RouteWarning      string
	RoomName          string
	Retired           bool
	Names             map[string]string
	CIDR              string
	Multi             bool
	RTT               [][3]int
	EndpointDiscovery bool
	Links             [][2]int
	Mesh              bool
	Peers             []Peer
	Warning           string
	Ready             bool
	PublicKey         string
	Running           bool
	LocalIP           string
	PeerIP            string
	Handshake         int64
}
type Config struct {
	Room, Bits      int
	Mesh            bool
	Peers           []Peer
	Local, Peer     netip.Addr
	Endpoint        netip.AddrPort
	Port            uint16
	private, remote []byte
}
type Session interface {
	Close()
	LastHandshake() (int64, error)
}
type Driver interface{ Open(Config) (Session, error) }

// Service owns one device identity and at most one live session.
type Service struct {
	mu     sync.Mutex
	driver Driver
	key    *ecdh.PrivateKey
	routes []control.Offer
	live   Session
	state  State
}

func New(d Driver) (*Service, error) {
	k, e := ecdh.X25519().GenerateKey(rand.Reader)
	if e != nil {
		return nil, e
	}
	return FromKey(d, k), nil
}
func (s *Service) config(r Request) (Config, error) {
	c := Config{Local: netip.MustParseAddr("10.66.0.1"), Peer: netip.MustParseAddr("10.66.0.2"), Port: 51820, private: s.key.Bytes()}
	switch r.Role {
	case "create":
		if r.Endpoint != "" {
			return c, errors.New("创建端无需填写对端地址")
		}
	case "join":
		c.Local, c.Peer = c.Peer, c.Local
		ep, e := netip.ParseAddrPort(strings.TrimSpace(r.Endpoint))
		if e != nil || !ep.Addr().Is4() || !ep.Addr().IsGlobalUnicast() || ep.Port() == 0 || netip.PrefixFrom(c.Local, 30).Contains(ep.Addr()) {
			return c, errors.New("请填写可达的 IPv4:UDP端口，不能使用隧道内地址")
		}
		c.Endpoint = ep
	default:
		return c, errors.New("未知角色")
	}
	b, e := base64.StdEncoding.DecodeString(strings.TrimSpace(r.PeerKey))
	if e != nil || len(b) != 32 || b[31]&128 != 0 {
		return c, errors.New("对端公钥格式错误")
	}
	pub, e := ecdh.X25519().NewPublicKey(b)
	if e != nil || pub.Equal(s.key.PublicKey()) {
		return c, errors.New("需要另一台设备的公钥")
	}
	if _, e = s.key.ECDH(pub); e != nil {
		return c, errors.New("无效的对端公钥")
	}
	c.remote = b
	return c, nil
}
func (s *Service) Start(r Request) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.live != nil {
		return errors.New("请先停止当前隧道")
	}
	c, e := s.config(r)
	if e != nil {
		return e
	}
	session, e := s.driver.Open(c)
	if e != nil {
		return e
	}
	s.live = session
	s.state.LocalIP = c.Local.String()
	s.state.PeerIP = c.Peer.String()
	p := Peer{IP: s.state.PeerIP, Key: base64.StdEncoding.EncodeToString(c.remote)}
	if c.Endpoint.IsValid() {
		p.Endpoint = c.Endpoint.String()
	}
	s.state.Peers = []Peer{p}
	s.state.Running = true
	return nil
}
func (s *Service) Stop() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.live != nil {
		s.live.Close()
		s.live = nil
		s.routes = nil
	}
	s.state = State{PublicKey: s.state.PublicKey}
}
func (s *Service) Status() (State, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	st := s.state
	if d, ok := s.live.(reporter); ok {
		return meshState(st, d)
	}
	if s.live != nil {
		h, e := s.live.LastHandshake()
		if e != nil {
			return st, e
		}
		if h > 0 && h <= time.Now().Unix() {
			st.Handshake = h
		}
	}
	return st, nil
}
