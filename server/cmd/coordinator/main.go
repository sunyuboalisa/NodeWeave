package main

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"flag"
	"fmt"
	"log"
	"math/big"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"strconv"
	"time"
)

func check(e error) {
	if e != nil {
		log.Fatal(e)
	}
}
func main() {
	addr := flag.String("init", "", "首次初始化时指定可达的 IPv4:端口")
	dir := flag.String("dir", "network", "网络目录")
	count := flag.Int("nodes", 16, "预留设备数")
	first := flag.String("init-if-missing", "", "仅当网络目录不存在时初始化，后续复用原证书和邀请")
	checkOnly := flag.Bool("check-only", false, "校验证书与邀请后退出，不监听端口")
	configPath := flag.String("config", "", "JSON 配置文件，默认查找程序旁的 coordinator.json")
	managed := flag.Bool("managed", false, "由桌面调试进程托管")
	bridgeKey := flag.String("bridge-key", "", "Windows loopback bridge key file")
	flag.Parse()
	if *managed {
		var gate [1]byte
		_, e := os.Stdin.Read(gate[:])
		check(e)
		if gate[0] != 1 {
			log.Fatal("invalid parent")
		}
	}
	listenIP := "0.0.0.0"
	explicit := false
	flag.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "init", "init-if-missing", "dir", "nodes":
			explicit = true
		}
	})
	if *configPath != "" && explicit {
		log.Fatal("-config 不能和旧版初始化参数混用")
	}
	if *configPath == "" && !explicit {
		exe, e := os.Executable()
		check(e)
		candidate := filepath.Join(filepath.Dir(exe), "coordinator.json")
		if _, e = os.Stat(candidate); e == nil {
			*configPath = candidate
		} else if !os.IsNotExist(e) {
			check(e)
		}
	}
	var cfg config
	if *configPath != "" {
		var e error
		cfg, e = readConfig(*configPath)
		check(e)
		listenIP = cfg.ListenIP
		*first = cfg.address()
		*dir = cfg.DataDir
		*count = cfg.Nodes
	}
	if *first != "" {
		if *addr != "" {
			log.Fatal("初始化参数冲突")
		}
		if _, err := os.Stat(*dir); os.IsNotExist(err) {
			*addr = *first
		} else if err != nil {
			check(err)
		}
	}
	path := func(name string) string { return filepath.Join(*dir, name) }
	if *addr != "" {
		a, e := netip.ParseAddrPort(*addr)
		check(e)
		if !a.Addr().Is4() || !a.Addr().IsGlobalUnicast() || a.Port() == 0 || *count < 2 || *count > 254 {
			log.Fatal("需要有效的局域网或公网地址和 2-254 个设备名额")
		}
		check(os.Mkdir(*dir, 0700))
		k, e := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		check(e)
		cert := &x509.Certificate{SerialNumber: big.NewInt(1), NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().AddDate(2, 0, 0), IPAddresses: []net.IP{a.Addr().AsSlice()}, KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
		der, e := x509.CreateCertificate(rand.Reader, cert, cert, &k.PublicKey, k)
		check(e)
		priv, e := x509.MarshalECPrivateKey(k)
		check(e)
		check(os.WriteFile(path("server.key"), pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: priv}), 0600))
		check(os.WriteFile(path("server.crt"), pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0600))

		check(os.WriteFile(path("count"), []byte(strconv.Itoa(*count)), 0600))
	}
	b, e := os.ReadFile(path("count"))
	check(e)
	n, e := strconv.Atoi(string(b))
	check(e)
	if n < 2 || n > 254 {
		log.Fatal("网络目录中的 count 无效")
	}
	configured := *first
	if *addr != "" {
		configured = *addr
	}
	r, address, e := loadAccess(*dir, configured, n, *checkOnly && *addr == "")
	check(e)
	if *configPath != "" {
		check(cfg.compatible(address, n))
	}
	r.Policy = cfg.Creation
	check(r.LoadRooms())
	a, e := netip.ParseAddrPort(address)
	check(e)
	server := http.Server{Addr: fmt.Sprintf("%s:%d", listenIP, a.Port()), Handler: withConsole(r, address), TLSConfig: &tls.Config{MinVersion: tls.VersionTLS13}, ReadTimeout: 8 * time.Second, WriteTimeout: 8 * time.Second, IdleTimeout: 15 * time.Second, MaxHeaderBytes: 32768}
	if *first != "" && address != *first {
		log.Printf("使用已有地址 %s，未覆盖网络目录", address)
	}
	abs, e := filepath.Abs(*dir)
	check(e)
	pair, e := tls.LoadX509KeyPair(path("server.crt"), path("server.key"))
	check(e)
	if *checkOnly {
		log.Printf("配置校验通过，未监听端口。数据目录 %s", abs)
		return
	}
	server.TLSConfig.Certificates = []tls.Certificate{pair}
	if *bridgeKey == "" {
		udpAddr, e := net.ResolveUDPAddr("udp4", server.Addr)
		check(e)
		udp, e := net.ListenUDP("udp4", udpAddr)
		check(e)
		defer udp.Close()
		go func() { log.Print("UDP endpoint listener: ", r.ServeProbes(udp)) }()
	}
	listener, e := net.Listen("tcp4", server.Addr)
	check(e)
	if *bridgeKey != "" {
		key, err := os.ReadFile(*bridgeKey)
		check(err)
		if len(key) != 32 {
			log.Fatal("invalid bridge key")
		}
		listener = bridged(listener, key, r)
	}
	log.Printf("NetDock 信令服务 https://%s | 监听 %s | 设备名额 %d | 数据目录 %s", address, listener.Addr(), n, abs)
	if *managed {
		fmt.Println("NETDOCK_SIGNAL_READY")
	}
	check(server.ServeTLS(listener, "", ""))
}
