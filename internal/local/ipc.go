package local

import (
	"encoding/json"
	"errors"
	"io"
	"net"
	"netdock/internal/control"
	"netdock/internal/tunnel"
	"time"
)

// Message is internal IPC, never registered with the WebView.
type Message struct {
	Plan    control.Plan
	Share   control.Share
	Route   control.Offer
	Room    int
	Action  string
	Request tunnel.Request
	Key     []byte
	Invite  *control.Ticket
}
type Reply struct {
	State tunnel.State
	Error string
}

func Call(msg Message) (tunnel.State, error) {
	var out Reply
	c, e := connect()
	if e != nil {
		return out.State, e
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(20 * time.Second))
	if e = json.NewEncoder(c).Encode(msg); e != nil {
		return out.State, e
	}
	if e = json.NewDecoder(io.LimitReader(c, 2<<20)).Decode(&out); e != nil {
		return out.State, e
	}
	if out.Error != "" {
		return out.State, errors.New(out.Error)
	}
	return out.State, nil
}
func Serve(c net.Conn, handle func(Message) (tunnel.State, error)) {
	defer c.Close()
	c.SetDeadline(time.Now().Add(25 * time.Second))
	var m Message
	if json.NewDecoder(io.LimitReader(c, 65536)).Decode(&m) != nil {
		return
	}
	defer clear(m.Key)
	st, e := handle(m)
	reply := Reply{State: st}
	if e != nil {
		reply.Error = e.Error()
	}
	json.NewEncoder(c).Encode(reply)
}
