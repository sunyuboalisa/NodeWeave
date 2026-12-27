package main

import (
	"bytes"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"netdock/internal/control"
	"netdock/server/registry"
	"os"
	"path/filepath"
)

// Keep old per-slot tickets only for existing installations. A new server
// stores its identity separately and needs no legacy membership.
func loadAccess(dir, configured string, n int, checkOnly bool) (*registry.Registry, string, error) {
	pair, err := tls.LoadX509KeyPair(filepath.Join(dir, "server.crt"), filepath.Join(dir, "server.key"))
	if err != nil {
		return nil, "", err
	}
	root := pair.Certificate[0]
	r := &registry.Registry{Dir: dir, Tokens: make([]string, n)}
	address := ""
	for i := range r.Tokens {
		raw, e := os.ReadFile(filepath.Join(dir, fmt.Sprintf("invite-%d.json", i+1)))
		if errors.Is(e, os.ErrNotExist) {
			continue
		}
		if e != nil {
			return nil, "", e
		}
		var t control.Ticket
		if json.Unmarshal(raw, &t) != nil || !bytes.Equal(root, t.Root) || len(t.Token) != 43 || (address != "" && address != t.Address) {
			return nil, "", fmt.Errorf("旧版邀请 %d 与服务器不匹配", i+1)
		}
		address = t.Address
		r.Tokens[i] = t.Token
	}
	path := filepath.Join(dir, "admin.json")
	raw, e := os.ReadFile(path)
	var a control.Admin
	if errors.Is(e, os.ErrNotExist) {
		if address == "" {
			address = configured
		}
		if address == "" {
			return nil, "", errors.New("缺少信令地址，请指定配置文件")
		}
		a = control.Admin{Kind: control.AdminKind, Credential: control.Ticket{Address: address, Root: root, Token: control.Token()}}
		if !checkOnly {
			data, err := json.Marshal(a)
			if err != nil {
				return nil, "", err
			}
			f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
			if err != nil {
				return nil, "", err
			}
			_, err = f.Write(data)
			ce := f.Close()
			if err != nil {
				return nil, "", err
			}
			if ce != nil {
				return nil, "", ce
			}
		}
	} else if e != nil {
		return nil, "", e
	} else if json.Unmarshal(raw, &a) != nil {
		return nil, "", errors.New("无法解析管理员凭据")
	}
	t := a.Credential
	ep, e := netip.ParseAddrPort(t.Address)
	if e != nil || !ep.Addr().Is4() || ep.Port() == 0 || a.Kind != control.AdminKind || len(t.Token) != 43 || !bytes.Equal(root, t.Root) || (address != "" && address != t.Address) {
		return nil, "", errors.New("管理员凭据与信令服务不匹配")
	}
	for _, v := range r.Tokens {
		if v == t.Token {
			return nil, "", errors.New("管理员凭据不能复用旧版邀请")
		}
	}
	r.ServerIP = ep.Addr()
	r.AdminToken = t.Token
	return r, t.Address, nil
}
