package main

import (
	"crypto/x509"
	"encoding/json"
	"errors"

	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"time"

	"netdock/internal/control"
)

func endpoint(s string) (netip.AddrPort, error) {
	a, e := netip.ParseAddrPort(strings.TrimSpace(s))
	if e != nil || !a.Addr().Is4() || !a.Addr().IsGlobalUnicast() || a.Port() == 0 {
		return a, errors.New("请填写有效的 IPv4 地址和 1–65535 的端口")
	}
	return a, nil
}
func validateTicket(t control.Ticket) error {
	ep, e := endpoint(t.Address)
	if e != nil {
		return e
	}
	cert, e := x509.ParseCertificate(t.Root)
	if e != nil || cert.VerifyHostname(ep.Addr().String()) != nil {
		return errors.New("邀请证书与服务器 IP 不匹配，请导入该服务器的新邀请")
	}
	if time.Now().Before(cert.NotBefore) || time.Now().After(cert.NotAfter) {
		return errors.New("邀请证书未生效或已过期")
	}
	return nil
}
func saveJSON(path string, v any) error {
	data, e := json.MarshalIndent(v, "", "  ")
	if e != nil {
		return e
	}
	f, e := os.CreateTemp(filepath.Dir(path), ".netdock-*")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	_, e = f.Write(data)
	closeErr := f.Close()
	if e != nil {
		return e
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), path)
}
