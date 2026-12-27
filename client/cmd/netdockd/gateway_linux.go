package main

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/netip"
	"netdock/internal/control"
	"netdock/internal/identity"
	"netdock/internal/local"
	"netdock/internal/signalclient"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"
)

// Headless gateway uses the same membership, tunnel and authorization paths as desktop.
func runGateway() error {
	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGTERM, os.Interrupt)
	defer cancel()
	raw, e := os.ReadFile(os.Getenv("NETDOCK_INVITE_FILE"))
	if e != nil {
		return e
	}
	code := strings.TrimSpace(string(raw))
	var x struct {
		ID     int
		Ticket control.Ticket
	}
	data, e := base64.RawURLEncoding.Strict().DecodeString(strings.TrimPrefix(code, "ND1-"))
	if !strings.HasPrefix(code, "ND1-") || e != nil || json.Unmarshal(data, &x) != nil || x.ID < 1 || x.ID > 254 || len(x.Ticket.Token) != 43 {
		return errors.New("invalid invitation")
	}
	share := control.Share{CIDR: os.Getenv("NETDOCK_TARGET"), Members: strings.Split(os.Getenv("NETDOCK_MEMBERS"), ","), Protocol: os.Getenv("NETDOCK_PROTOCOL"), Ports: os.Getenv("NETDOCK_PORTS")}
	plan := control.Plan{Shares: []control.Share{share}}
	if e = control.ValidateShares(plan.Shares, netip.Prefix{}); e != nil {
		return e
	}
	dir, e := os.UserConfigDir()
	if e != nil {
		return e
	}
	dir += "/NetDock"
	if e = os.MkdirAll(dir, 0700); e != nil {
		return e
	}
	path := fmt.Sprintf("%s/%x", dir, sha256.Sum256(data))
	key, e := identity.Load(path + ".key")
	if e != nil {
		return e
	}
	token, e := os.ReadFile(path + ".member")
	if errors.Is(e, os.ErrNotExist) {
		token = []byte(control.Token())
		if e = os.WriteFile(path+".member", token, 0600); e != nil {
			return e
		}
	} else if e != nil {
		return e
	}
	if len(token) != 43 {
		return errors.New("invalid member file")
	}
	if _, e = os.Stat(path + ".joined"); errors.Is(e, os.ErrNotExist) {
		info, err := signalclient.RoomRequest(x.Ticket, ctx, "join", string(token))
		if err != nil {
			return err
		}
		if info.ID != x.ID || info.Code != x.Ticket.Token {
			return errors.New("incorrect room")
		}
		if e = os.WriteFile(path+".joined", []byte("joined"), 0600); e != nil {
			return e
		}
	} else if e != nil {
		return e
	}
	x.Ticket.Token = fmt.Sprintf("%d.%s", x.ID, token)
	f := fleet{ctx: ctx}
	defer f.close()
	msg := local.Message{Room: x.ID, Action: "room-start", Invite: &x.Ticket, Plan: plan, Key: key.Bytes()}
	msg.Request.Role = "mesh"
	st, e := f.handle(msg)
	if e != nil {
		return e
	}
	log.Printf("room %d, IP %s, target %s %s %s", x.ID, st.LocalIP, share.CIDR, share.Protocol, share.Ports)
	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()
	for {
		if st.RouteWarning != "" {
			log.Print(st.RouteWarning)
		}
		if st.Warning != "" {
			log.Print(st.Warning)
		}
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
		}
		f.nets[x.ID].tick()
		st, e = f.handle(local.Message{Room: x.ID, Action: "room-status"})
		if e != nil {
			return e
		}
		if !st.Running {
			return errors.New("gateway disconnected")
		}
	}
}
