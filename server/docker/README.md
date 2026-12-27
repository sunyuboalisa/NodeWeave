# NetDock 独立信令服务（Linux amd64 容器）

解压后在本目录创建 .env（复制 .env.example），填入客户端可访问的服务器 IPv4。默认端口 9443 同时使用 TCP 和 UDP。网络有 NAT 时需保证两种协议都能到达容器。Windows Podman 的本机转发可能仅限回环地址，请从另一台设备验证。

```sh
podman build -t localhost/netdock-signal:standalone .
podman compose up -d
podman compose logs signal
podman compose stop
podman compose start
```

已包含静态服务端程序 payload，无需 Go、Node、NetDock 客户端或桌面环境。Docker 用户将 podman 替换为 docker 即可。使用 Linux 主机也可以直接运行 chmod +x payload，再执行 ./payload -init-if-missing 192.168.1.10:9443 -dir network -nodes 16，替换示例 IP。

首次启动自动生成独立证书、管理凭据和网络数据，保存在容器 /data/network 对应的命名卷中。保留该卷，避免使用 down -v。重新启动会复用原地址和证书。不要分发数据卷和 admin.json。默认允许可连接的用户创建网络，建议仅在可信网络开放。
