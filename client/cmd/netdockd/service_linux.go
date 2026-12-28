package main

import (
	"golang.org/x/sys/unix"
	"log"
	"net"

	"os"

	"strconv"
)

// Linux keeps the host firewall unchanged.
func roomFirewall(int, string, string) error { return nil }
func authorized(c net.Conn, uid uint32) bool {
	u, ok := c.(*net.UnixConn)
	if !ok {
		return false
	}
	raw, err := u.SyscallConn()
	if err != nil {
		return false
	}
	valid := false
	err = raw.Control(func(fd uintptr) {
		cred, e := unix.GetsockoptUcred(int(fd), unix.SOL_SOCKET, unix.SO_PEERCRED)
		valid = e == nil && cred.Uid == uid
	})
	return err == nil && valid
}
func configureDNS(bool) error { return nil }
func main() {
	if len(os.Args) == 2 && os.Args[1] == "gateway" {
		if err := runGateway(); err != nil {
			log.Fatal(err)
		}
		return
	}
	if len(os.Args) != 2 {
		log.Fatal("missing uid")
	}
	uid, err := strconv.ParseUint(os.Args[1], 10, 32)
	if err != nil {
		log.Fatal(err)
	}
	fd := os.NewFile(3, "systemd")
	l, e := net.FileListener(fd)
	if e != nil {
		log.Fatal(e)
	}
	fd.Close()
	serveDesktop(l, uid)
}
