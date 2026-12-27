package main

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"netdock/internal/control"
	"netdock/internal/identity"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type ServerInfo struct {
	Address, Fingerprint, Mode, DeviceID string
	Limit                                int
	Ready                                bool
}

func (a *App) serverFile() string {
	return filepath.Join(filepath.Dir(a.invite), "creation-server.json")
}
func (a *App) serverTicket() (control.Ticket, error) {
	var t control.Ticket
	b, e := os.ReadFile(a.serverFile())
	if os.IsNotExist(e) {
		return t, errors.New("请先配置信令服务器地址")
	}
	if e != nil {
		return t, e
	}
	if json.Unmarshal(b, &t) != nil || t.Token != "" {
		return t, errors.New("请重新配置信令地址")
	}
	return t, validateTicket(t)
}
func fingerprint(t control.Ticket) string { return fmt.Sprintf("%X", sha256.Sum256(t.Root)) }

// Keep a separate, random creator capability per pinned server. Never export it with invitations.
func (a *App) creator(t control.Ticket, create bool) (control.Ticket, error) {
	a.settingsMu.Lock()
	defer a.settingsMu.Unlock()
	t.Token = ""
	p := filepath.Join(filepath.Dir(a.invite), "creator-"+fingerprint(t)+".dpapi")
	data, e := os.ReadFile(p)
	if create && os.IsNotExist(e) {
		raw := []byte("owner." + control.Token())
		defer clear(raw)
		data, e = identity.Seal(raw)
		if e != nil {
			return t, e
		}
		f, err := os.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if err != nil {
			return t, err
		}
		_, e = f.Write(data)
		ce := f.Close()
		if e == nil {
			e = ce
		}
	}
	if e != nil {
		return t, e
	}
	b, e := identity.Unseal(data)
	if e != nil {
		return t, e
	}
	defer clear(b)
	t.Token = string(b)
	if control.OwnerID(t.Token) == "" {
		return t, errors.New("创建者凭据损坏")
	}
	return t, nil
}
func (a *App) CreationSettings() (ServerInfo, error) {
	a.load()
	if a.err != nil {
		return ServerInfo{}, a.err
	}
	t, e := a.serverTicket()
	if e != nil {
		if _, err := os.Stat(a.serverFile()); os.IsNotExist(err) {
			return ServerInfo{}, nil
		}
		return ServerInfo{}, e
	}
	return ServerInfo{Ready: true, Address: t.Address, Fingerprint: fingerprint(t)}, nil
}
func discover(ctx context.Context, address string) (control.Ticket, error) {
	ep, e := endpoint(strings.TrimSuffix(strings.TrimPrefix(strings.TrimSpace(address), "https://"), "/"))
	if e != nil {
		return control.Ticket{}, e
	}
	t := control.Ticket{Address: ep.String()}
	d := tls.Dialer{Config: &tls.Config{MinVersion: tls.VersionTLS13}}
	c, e := d.DialContext(ctx, "tcp", t.Address)
	var verify *tls.CertificateVerificationError
	if e == nil {
		defer c.Close()
		t.Root = c.(*tls.Conn).ConnectionState().PeerCertificates[0].Raw
	} else if errors.As(e, &verify) && len(verify.UnverifiedCertificates) > 0 {
		// Self-signed coordinator. Only collect the public leaf here. The next request verifies it.
		t.Root = verify.UnverifiedCertificates[0].Raw
	} else {
		return t, fmt.Errorf("无法连接信令服务器：%w", e)
	}
	return t, validateTicket(t)
}
func policy(ctx context.Context, t control.Ticket) (control.CreationPolicy, error) {
	ctx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	var p control.CreationPolicy
	cert, e := x509.ParseCertificate(t.Root)
	if e != nil {
		return p, e
	}
	pool := x509.NewCertPool()
	pool.AddCert(cert)
	tr := http.Transport{TLSClientConfig: &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS13}, DisableKeepAlives: true}
	req, e := http.NewRequestWithContext(ctx, "GET", "https://"+t.Address+"/v1/creation", nil)
	if e != nil {
		return p, e
	}
	res, e := tr.RoundTrip(req)
	if e != nil {
		return p, e
	}
	defer res.Body.Close()
	if res.StatusCode != 200 || json.NewDecoder(io.LimitReader(res.Body, 1024)).Decode(&p) != nil || (p.Mode != "open" && p.Mode != "authorized" && p.Mode != "private") {
		return p, errors.New("请升级信令服务器以支持创建者权限")
	}
	return p, nil
}
func (a *App) TestServer(address string) (ServerInfo, error) { return a.configureServer(address, "") }
func (a *App) SaveServer(address, pin string) (ServerInfo, error) {
	if pin == "" {
		return ServerInfo{}, errors.New("请先测试连接")
	}
	return a.configureServer(address, pin)
}
func (a *App) configureServer(address, pin string) (ServerInfo, error) {
	a.load()
	var out ServerInfo
	if a.err != nil {
		return out, a.err
	}
	ctx, cancel := context.WithTimeout(a.ctx, 7*time.Second)
	defer cancel()
	t, e := discover(ctx, address)
	if e != nil {
		return out, e
	}
	fp := fingerprint(t)
	if pin != "" && fp != pin {
		return out, errors.New("证书已变化，请重新核对指纹")
	}
	p, e := policy(ctx, t)
	if e != nil {
		return out, e
	}
	owner, e := a.creator(t, true)
	if e != nil {
		return out, e
	}
	out = ServerInfo{Address: t.Address, Fingerprint: fp, Mode: p.Mode, Limit: p.Limit, DeviceID: control.OwnerID(owner.Token)}
	if pin != "" {
		if e = saveJSON(a.serverFile(), t); e != nil {
			return ServerInfo{}, e
		}
		out.Ready = true
	}
	return out, nil
}
func (a *App) managementTicket(m membership) (control.Ticket, error) {
	if m.Owner == "" {
		return control.Ticket{}, errors.New("旧网络请在 Web 后台管理")
	}
	t, e := a.creator(m.Shared, false)
	if e != nil || control.OwnerID(t.Token) != m.Owner {
		return control.Ticket{}, errors.New("仅创建者设备可管理此网络")
	}
	return t, nil
}
