package main

import (
	"encoding/binary"
	"io"
	"log"
	"net"
	"net/netip"
	"os"
	"time"
)

func main() {
	if len(os.Args) != 4 {
		log.Fatal("usage: bridge LAN_IP:PORT LOOPBACK:PORT keyfile")
	}
	key, e := os.ReadFile(os.Args[3])
	if e != nil || len(key) != 32 {
		log.Fatal("invalid keyfile")
	}
	dst := netip.MustParseAddrPort(os.Args[2])
	if !dst.Addr().IsLoopback() {
		log.Fatal("require loopback")
	}
	l, e := net.Listen("tcp4", os.Args[1])
	if e != nil {
		log.Fatal(e)
	}
	u, e := net.ListenUDP("udp4", net.UDPAddrFromAddrPort(netip.MustParseAddrPort(os.Args[1])))
	if e != nil {
		log.Fatal(e)
	}
	slots := make(chan struct{}, 96)
	relay := func(src netip.AddrPort, c net.Conn, packet []byte) {
		defer func() { <-slots }()
		if c != nil {
			defer c.Close()
		}
		out, err := net.DialTimeout("tcp4", dst.String(), 2*time.Second)
		if err != nil {
			return
		}
		defer out.Close()
		end := time.Now().Add(18 * time.Second)
		out.SetDeadline(end)
		h := make([]byte, 39)
		copy(h, key)
		ip := src.Addr().Unmap().As4()
		copy(h[32:], ip[:])
		binary.BigEndian.PutUint16(h[36:], src.Port())
		if c == nil {
			h[38] = 1
			out.Write(append(h, packet...))
			return
		}
		c.SetDeadline(end)
		if _, err = out.Write(h); err != nil {
			return
		}
		go func() { io.Copy(out, c); out.(*net.TCPConn).CloseWrite() }()
		io.Copy(c, out)
	}
	go func() {
		var buf [64]byte
		for {
			n, src, err := u.ReadFromUDPAddrPort(buf[:])
			if err != nil {
				log.Fatal(err)
			}
			if n == 47 && string(buf[:4]) == "ND01" {
				select {
				case slots <- struct{}{}:
					go relay(src, nil, append([]byte(nil), buf[:n]...))
				default:
				}
			}
		}
	}()
	for {
		c, err := l.Accept()
		if err != nil {
			log.Fatal(err)
		}
		select {
		case slots <- struct{}{}:
			go relay(c.RemoteAddr().(*net.TCPAddr).AddrPort(), c, nil)
		default:
			c.Close()
		}
	}
}
