package direct

import (
	"bytes"
	"encoding/binary"
	"io"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func wait(t *testing.T, e *Engine, kind string, pending bool) Job {
	t.Helper()
	for i := 0; i < 500; i++ {
		for _, j := range e.Snapshot().Jobs {
			if j.Kind == kind && ((pending && j.Pending) || (!pending && !j.Active)) {
				return j
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("timeout", kind, e.Snapshot())
	return Job{}
}
func TestRoundTrip(t *testing.T) {
	a, b := &Engine{}, &Engine{}
	a.Update("127.0.0.1", map[string]string{"127.0.0.2": "b"})
	b.Update("127.0.0.2", map[string]string{"127.0.0.1": "a"})
	defer a.Update("", nil)
	defer b.Update("", nil)
	f := filepath.Join(t.TempDir(), "文件.bin")
	data := bytes.Repeat([]byte("abc"), 1000000)
	if err := os.WriteFile(f, data, 0600); err != nil {
		t.Fatal(err)
	}
	if a.Start("127.0.0.3", f) == nil {
		t.Fatal("unknown peer")
	}
	if err := a.Start("127.0.0.2", f); err != nil {
		t.Fatal(err)
	}
	j := wait(t, b, "receive", true)
	dir := t.TempDir()
	if err := b.Action(j.ID, "answer", dir); err != nil {
		t.Fatal(err)
	}
	if result := wait(t, a, "send", false); result.Stage != "已完成" {
		t.Fatal(result)
	}
	got, e := os.ReadFile(filepath.Join(dir, "文件.bin"))
	if e != nil || !bytes.Equal(got, data) {
		t.Fatal(e, "wrong payload")
	}
	if err := a.Start("127.0.0.2", ""); err != nil {
		t.Fatal(err)
	}
	r := wait(t, a, "test", false)
	if r.Up <= 0 || r.Down <= 0 || r.RTT <= 0 {
		t.Fatal(r)
	}
	t.Log("verified bytes", len(got), "speed bytes", r.Done)
}
func TestNames(t *testing.T) {
	for _, s := range []string{"../a", "a:b", "a\\b", "/a", ".", "..", "x.", "a\nname"} {
		if safeName(s) {
			t.Fatal(s)
		}
	}
}
func TestCorrupt(t *testing.T) {
	a, b := net.Pipe()
	defer a.Close()
	defer b.Close()
	go func() {
		var ready [1]byte
		io.ReadFull(a, ready[:])
		binary.Write(a, binary.BigEndian, uint32(1))
		a.Write([]byte{2})
		a.Write(make([]byte, 32))
	}()
	dir := t.TempDir()
	e := new(Engine)
	if e.receive(&task{Job: Job{Name: "data", Size: 1}}, b, dir) == nil {
		t.Fatal("bad digest")
	}
	files, _ := os.ReadDir(dir)
	if len(files) > 0 {
		t.Fatal("partial file retained")
	}
}
func TestRejectAndNoOverwrite(t *testing.T) {
	for _, mode := range []string{"reject", "exists", "cancel"} {
		t.Run(mode, func(t *testing.T) {
			a, b := new(Engine), new(Engine)
			a.Update("127.0.0.1", map[string]string{"127.0.0.2": "b"})
			b.Update("127.0.0.2", map[string]string{"127.0.0.1": "a"})
			defer a.Update("", nil)
			defer b.Update("", nil)
			f := filepath.Join(t.TempDir(), "data")
			if err := os.WriteFile(f, []byte("payload"), 0600); err != nil {
				t.Fatal(err)
			}
			dir := t.TempDir()
			dest := filepath.Join(dir, "data")
			if mode == "exists" {
				if err := os.WriteFile(dest, []byte("original"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			if err := a.Start("127.0.0.2", f); err != nil {
				t.Fatal(err)
			}
			j := wait(t, b, "receive", true)
			act := "answer"
			if mode == "reject" {
				dir = ""
			}
			if mode == "cancel" {
				act = "cancel"
			}
			if err := b.Action(j.ID, act, dir); err != nil {
				t.Fatal(err)
			}
			if wait(t, a, "send", false).Stage == "已完成" {
				t.Fatal("unexpected success")
			}
			if data, err := os.ReadFile(dest); mode == "exists" && string(data) != "original" || mode != "exists" && !os.IsNotExist(err) {
				t.Fatal("unexpected file")
			}
		})
	}
}
