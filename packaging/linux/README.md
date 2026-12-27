# NetDock · Ubuntu 24.04 amd64

使用开启 systemd 的 Ubuntu，内核需要提供 /dev/net/tun。WSL2 可在 XFCE 远程桌面启动。请用普通桌面账号执行以下命令。

## 安装

从项目根目录运行，后两行将本机通信套接字授权给当前 UID。

```bash
sudo apt install ./build/netdock_0.1.0-1_amd64.deb
sudo systemctl daemon-reload
sudo systemctl enable --now "netdock@$(id -u).socket"
netdock
```

也可从应用菜单的网络分类打开 NetDock。用已有节点生成的邀请码加入网络。设备身份和成员信息保存在 ~/.config/NetDock，Linux 使用独立的本地密钥。包装密钥和密文同处用户目录，须保护整个目录。不要把 Windows 的身份文件复制过来。

后台由 systemd 按需启动，使用动态用户和 CAP_NET_ADMIN。完全退出时停止后台，套接字保留用于下一次启动。客户端不自动放行 Linux 防火墙，也不启动信令服务器。

## 从源码构建

准备 go.mod 指定版本的 Go、Node.js 和 npm。以下命令在仓库根目录执行。

```bash
sudo apt install build-essential pkg-config libgtk-3-dev libwebkit2gtk-4.1-dev
(cd frontend && npm ci && npm run build)
go test -tags desktop,production,webkit2_41 ./...
bash packaging/linux/build.sh
```

## 卸载

先完全退出客户端，再执行以下命令。用户资料会保留。

```bash
sudo systemctl disable --now "netdock@$(id -u).socket"
sudo systemctl stop "netdock@$(id -u).service"
sudo apt remove netdock
sudo systemctl daemon-reload
```
