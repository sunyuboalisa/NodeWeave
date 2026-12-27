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
	"netdock/internal/control"
	"time"
)

func RoomRequest(t control.Ticket, ctx context.Context, action, body string) (control.Room, error) {
	return request(t, ctx, action, body, "")
}
func CreateOwned(t control.Ticket, ctx context.Context, action, body, admin string) (control.Room, error) {
	if action != "rooms" && action != "rooms/cidr" {
		return control.Room{}, errors.New("无效创建操作")
	}
	return request(t, ctx, action, body, admin)
}
func request(t control.Ticket, ctx context.Context, action, body, admin string) (control.Room, error) {
	var out control.Room
	root, e := x509.ParseCertificate(t.Root)
	if e != nil {
		return out, e
	}
	pool := x509.NewCertPool()
	pool.AddCert(root)
	client := http.Client{Timeout: 6 * time.Second, Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS13}, DisableKeepAlives: true}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	req, e := http.NewRequestWithContext(ctx, "POST", "https://"+t.Address+"/v1/"+action, bytes.NewBufferString(body))
	if e != nil {
		return out, e
	}
	if admin != "" {
		req.Header.Set("X-NetDock-Admin", admin)
	}
	req.Header.Set("Authorization", "Bearer "+t.Token)
	res, e := client.Do(req)
	if e != nil {
		return out, e
	}
	defer res.Body.Close()
	if action == "domain" {
		switch res.StatusCode {
		case 204:
			return out, nil
		case 400:
			return out, errors.New("请输入 1–63 位英文、数字或短横线，首尾不能为短横线，node-数字 为保留名称")
		case 403, 401:
			return out, errors.New("仅网络创建者或设备本人可修改域名")
		case 409:
			return out, errors.New("该域名在当前网络已被占用")
		case 412:
			return out, errors.New("域名已被更新，请刷新后重试")
		case 404:
			return out, errors.New("请升级信令服务器以支持域名管理")
		}
	}
	switch res.StatusCode {
	case 429:
		return out, errors.New("本设备已达到创建网络数量上限")
	case 403, 401:
		if action == "rooms" || action == "rooms/cidr" {
			return out, errors.New("服务器未授权本设备创建网络，请检查创建策略及服务端版本")
		}
		if action == "rooms/update" || action == "rooms/destroy" {
			return out, errors.New("无权管理此网络，请使用创建网络的设备")
		}
		if action == "nickname" {
			return out, errors.New("只有本网络成员能修改自己的昵称")
		}
		if action == "join" {
			return out, errors.New("邀请码无效，请重新复制")
		}
		return out, errors.New("访问密钥无效，请在设置中重新登录")
	case 404:
		return out, errors.New("请升级信令服务器以支持多网络")
	case 410:
		return out, control.ErrRoomGone
	case 412:
		return out, errors.New("其他管理员已修改该网络，请刷新后重试")
	case 507:
		return out, errors.New("网络已停用，服务端残留文件需检查")
	case 409:
		return out, errors.New("网络名称已存在，或网段与已有网络、保留网段或信令地址冲突")
	case 400:
		return out, errors.New("请检查网络名称和私有 IPv4 网段")
	case 422:
		if action == "rooms/update" {
			return out, errors.New("网段太小，无法容纳已分配的设备地址")
		}
		return out, errors.New("网络或成员名额已满")
	case 204:
		if action == "rooms/destroy" || action == "admin/check" || action == "nickname" {
			return out, nil
		}
		return out, errors.New("服务器未返回网络信息")
	case 200:
	default:
		return out, fmt.Errorf("信令服务返回 %d", res.StatusCode)
	}
	e = json.NewDecoder(io.LimitReader(res.Body, 2048)).Decode(&out)
	if e != nil || out.ID < 1 || out.ID > 254 || len(out.Code) != 43 {
		return control.Room{}, errors.New("网络信息无效")
	}
	return out, nil
}
