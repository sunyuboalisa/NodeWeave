package control

import (
	"crypto/rand"
	"encoding/base64"
	"errors"
)

type Node struct {
	Key, IP, Endpoint string
	Seen              int64
}

var ErrDenied = errors.New("邀请或设备绑定被拒绝")

type Snapshot struct {
	Domains     map[string]string
	Offers      []Offer
	Routing     bool
	MultiRoutes bool
	RoomName    string
	Names       map[string]string
	RoomID      int
	CIDR        string
	RTT         [][3]int          `json:",omitempty"` // source slot, target slot, round trip in microseconds
	Retain      map[string]string `json:",omitempty"`
	Probe       string            `json:",omitempty"`
	Links       [][2]int          `json:",omitempty"`
	Local       string
	Peers       []Node
}
type Ticket struct {
	Address, Token string
	Root           []byte
}

func Token() string {
	b := make([]byte, 32)
	rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}
