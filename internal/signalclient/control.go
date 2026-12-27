package signalclient

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"netdock/internal/control"
	"strconv"
	"strings"
	"time"
)

func Sync(t control.Ticket, ctx context.Context, key string, recent ...string) (control.Snapshot, error) {
	return SyncLatency(t, ctx, key, nil, recent...)
}
func SyncLatency(t control.Ticket, ctx context.Context, key string, row map[int]int, recent ...string) (control.Snapshot, error) {
	return SyncRoutes(t, ctx, key, row, nil, recent...)
}
func SyncRoutes(t control.Ticket, ctx context.Context, key string, row map[int]int, share []control.Share, recent ...string) (control.Snapshot, error) {
	var out control.Snapshot
	root, e := x509.ParseCertificate(t.Root)
	if e != nil {
		return out, e
	}
	addr, e := netip.ParseAddrPort(t.Address)
	if e != nil || !addr.Addr().Is4() || addr.Port() == 0 {
		return out, errors.New("协调地址无效")
	}
	pool := x509.NewCertPool()
	pool.AddCert(root)
	tr := &http.Transport{TLSClientConfig: &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS13}, DisableKeepAlives: true}
	client := http.Client{Transport: tr, Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	req, e := http.NewRequestWithContext(ctx, "POST", "https://"+t.Address+"/v1/sync", bytes.NewBufferString(key))
	if e != nil {
		return out, e
	}
	req.Header.Set("X-NetDock-Probe", "1")
	if len(share) > 0 {
		b, _ := json.Marshal(share)
		req.Header.Set("X-NetDock-control.Share", string(b))
	}
	req.Header.Set("Authorization", "Bearer "+t.Token)
	ids := []string{"v1"}
	for _, ip := range recent {
		if a, err := netip.ParseAddr(ip); err == nil && a.Is4() {
			ids = append(ids, strconv.Itoa(int(a.As4()[3])))
		}
	}
	if row != nil {
		raw, _ := json.Marshal(row)
		req.Header.Set("X-NetDock-RTT", string(raw))
	}
	req.Header.Set("X-NetDock-Recent", strings.Join(ids, ","))
	res, e := client.Do(req)
	if e != nil {
		return out, e
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case 401, 403, 409:
		if strings.Contains(t.Token, ".") && res.StatusCode == 401 {
			return out, fmt.Errorf("%w：%w", control.ErrDenied, control.ErrRoomGone)
		}
		return out, fmt.Errorf("协调服务返回 %d：%w，请导入本机专属邀请", res.StatusCode, control.ErrDenied)
	}
	if res.StatusCode != 200 {
		return out, fmt.Errorf("协调服务返回 %d，请检查设备邀请文件与公钥绑定", res.StatusCode)
	}
	e = json.NewDecoder(io.LimitReader(res.Body, 2<<20)).Decode(&out)
	return out, e
}
