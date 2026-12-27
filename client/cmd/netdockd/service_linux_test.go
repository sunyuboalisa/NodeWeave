package main

import (
	"net"
	"os"
	"path/filepath"
	"testing"
)

func TestSocketOwner(t *testing.T) {
	p := filepath.Join(t.TempDir(), "test.sock")
	l, e := net.Listen("unix", p)
	if e != nil {
		t.Fatal(e)
	}
	defer l.Close()
	c, e := net.Dial("unix", p)
	if e != nil {
		t.Fatal(e)
	}
	defer c.Close()
	s, e := l.Accept()
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	uid := uint32(os.Getuid())
	if !authorized(s, uid) || authorized(s, uid+1) {
		t.Fatal("wrong IPC peer")
	}
}
