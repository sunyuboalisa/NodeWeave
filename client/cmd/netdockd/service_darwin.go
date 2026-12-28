package main

import (
	"bytes"
	"errors"
	"fmt"
	"golang.org/x/sys/unix"
	"log"
	"net"
	"netdock/internal/vdns"
	"os"
	"strconv"
)

func roomFirewall(int, string, string) error { return nil }
func authorized(c net.Conn, uid uint32) bool {
	u, ok := c.(*net.UnixConn)
	if !ok {
		return false
	}
	raw, e := u.SyscallConn()
	if e != nil {
		return false
	}
	valid := false
	e = raw.Control(func(fd uintptr) {
		cred, err := unix.GetsockoptXucred(int(fd), unix.SOL_LOCAL, unix.LOCAL_PEERCRED)
		valid = err == nil && cred.Uid == uid
	})
	return e == nil && valid
}
func configureDNS(on bool) error {
	const p = "/etc/resolver/netdock"
	data := []byte("# NodeWeave\nnameserver 127.0.0.1\nport 53535\n")
	if !on {
		if b, e := os.ReadFile(p); e == nil && bytes.Equal(b, data) {
			return os.Remove(p)
		}
		return nil
	}
	if err := os.MkdirAll("/etc/resolver", 0755); err != nil {
		return err
	}
	f, e := os.OpenFile(p, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
	if e != nil {
		return e
	}
	_, e = f.Write(data)
	return errors.Join(e, f.Close())
}
func main() {
	uid, e := strconv.ParseUint(os.Getenv("SUDO_UID"), 10, 32)
	if e != nil || uid == 0 || os.Geteuid() != 0 {
		log.Fatal("Start the helper with sudo from your desktop account")
	}
	p := fmt.Sprintf("/var/run/nodeweave-%d.sock", uid)
	l, e := net.Listen("unix", p)
	if e != nil {
		log.Fatal(e)
	}
	defer l.Close()
	if os.Chmod(p, 0600) != nil || os.Chown(p, int(uid), -1) != nil {
		log.Print("socket permission failure")
		return
	}
	vdns.Address = "127.0.0.1:53535"
	serveDesktop(l, uid)
}
