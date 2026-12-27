# NetDock 独立信令服务器

在源码包解压目录或完整仓库根目录执行以下命令。使用 go.mod 指定版本的 Go 即可，Web 管理页面随程序编译。把示例 IPv4 换成其他设备能访问的服务器地址。

```sh
go build -o coordinator ./server/cmd/coordinator
./coordinator -init-if-missing 192.168.1.10:9443 -nodes 16 -dir ./network
```

Windows 可使用 `go build -o coordinator.exe ./server/cmd/coordinator`，然后运行 `.\coordinator.exe` 并附上相同参数。

保留 network 数据目录，重启复用证书和网络配置。请勿分发此目录。客户端需要能访问服务器的 TCP 和 UDP 9443。

完整仓库中使用 PowerShell 7 运行 `./server/docker/package.ps1`，可在 build 下生成独立源码包和 Linux amd64 容器部署包。源码包只含运行所需代码与 Web 资源，集成测试保留在完整仓库。容器部署包的使用方法见包内 README.md。
