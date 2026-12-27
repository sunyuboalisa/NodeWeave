package direct

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const sample = 16 << 20

type header struct {
	Kind, Name string
	Size       int64
}

func offer(c net.Conn, h header) error {
	b, e := json.Marshal(h)
	if e != nil {
		return e
	}
	if len(b) > 2048 {
		return errors.New("文件名过长")
	}
	if e = binary.Write(c, binary.BigEndian, uint16(len(b))); e != nil {
		return e
	}
	_, e = c.Write(b)
	return e
}
func readOffer(c net.Conn) (header, error) {
	var n uint16
	var h header
	if e := binary.Read(c, binary.BigEndian, &n); e != nil || n == 0 || n > 2048 {
		return h, errors.New("invalid header")
	}
	b := make([]byte, n)
	if _, e := io.ReadFull(c, b); e != nil {
		return h, e
	}
	if e := json.Unmarshal(b, &h); e != nil {
		return h, e
	}
	if h.Kind == "test" || h.Kind == "ping" {
		return h, nil
	}
	if h.Kind != "file" || h.Size < 0 || !safeName(h.Name) {
		return h, errors.New("invalid offer")
	}
	return h, nil
}
func safeName(s string) bool {
	if !filepath.IsLocal(s) || s == "." || strings.HasSuffix(s, ".") || strings.HasSuffix(s, " ") || strings.ContainsAny(s, "/\\:<>|?*\"") {
		return false
	}
	for _, r := range s {
		if r < 32 || r >= 0x202a && r <= 0x202e || r >= 0x2066 && r <= 0x2069 {
			return false
		}
	}
	return true
}
func reply(c net.Conn, b byte) error { _, e := c.Write([]byte{b}); return e }
func expect(c net.Conn, b byte) error {
	var got [1]byte
	if _, e := io.ReadFull(c, got[:]); e != nil {
		return e
	}
	if got[0] != b {
		return errors.New("对端拒绝、忙碌或校验失败")
	}
	return nil
}
func (e *Engine) incoming(l net.Listener, c net.Conn) {
	ip, _, _ := net.SplitHostPort(c.RemoteAddr().String())
	c.SetDeadline(time.Now().Add(5 * time.Second))
	h, err := readOffer(c)
	if err != nil {
		return
	}
	e.mu.Lock()
	if _, ok := e.peers[ip]; !ok || l != e.listener {
		e.mu.Unlock()
		return
	}
	if h.Kind == "ping" {
		e.mu.Unlock()
		reply(c, 1)
		return
	}
	if h.Kind == "test" {
		if time.Since(e.attempts[ip]) < 10*time.Second {
			e.mu.Unlock()
			reply(c, 0)
			return
		}
		e.attempts[ip] = time.Now()
		e.mu.Unlock()
		c.SetDeadline(time.Now().Add(time.Minute))
		for i := 0; i < 4; i++ {
			if expect(c, 1) != nil || reply(c, 1) != nil {
				return
			}
		}
		if _, err = io.CopyN(io.Discard, c, sample); err != nil {
			return
		}
		if reply(c, 1) != nil {
			return
		}
		io.CopyN(c, zeros{}, sample)
		return
	}
	j, err := e.add(ip, "receive", h.Name, h.Size)
	if err != nil {
		e.mu.Unlock()
		reply(c, 0)
		return
	}
	j.conn = c
	j.Pending = true
	j.Stage = "等待接收"
	e.mu.Unlock()
	c.SetDeadline(time.Now().Add(95 * time.Second))
	select {
	case dir := <-j.decision:
		if dir == "" {
			reply(c, 0)
			err = errors.New("已拒绝")
		} else {
			err = e.receive(j, c, dir)
		}
	case <-time.After(90 * time.Second):
		reply(c, 0)
		err = errors.New("接收确认超时")
	}
	if err != nil {
		reply(c, 0)
	}
	e.finish(j, err)
}
func (e *Engine) stage(j *task, s string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if j.Active {
		j.Stage = s
		j.last = time.Now()
		j.base = j.Done
	}
}
func (e *Engine) progress(j *task, n int) {
	e.mu.Lock()
	defer e.mu.Unlock()
	j.Done += int64(n)
	if dt := time.Since(j.last).Seconds(); dt >= .3 {
		j.Speed = float64(j.Done-j.base) / dt
		j.last = time.Now()
		j.base = j.Done
	}
}

type zeros struct{}

func (zeros) Read(b []byte) (int, error) { clear(b); return len(b), nil }

type meter struct {
	e *Engine
	j *task
}

func (m meter) Write(b []byte) (int, error) { m.e.progress(m.j, len(b)); return len(b), nil }
func (e *Engine) test(j *task, c net.Conn) error {
	c.SetDeadline(time.Now().Add(time.Minute))
	if err := offer(c, header{Kind: "test"}); err != nil {
		return err
	}
	var total int64
	for i := 0; i < 4; i++ {
		t := ticks()
		if err := reply(c, 1); err != nil {
			return err
		}
		if err := expect(c, 1); err != nil {
			return err
		}
		if i > 0 {
			total += ticks() - t
		}
	}
	e.mu.Lock()
	j.RTT = seconds(total) * 1000 / 3
	e.mu.Unlock()
	e.stage(j, "上传测速")
	t := ticks()
	if _, err := io.CopyN(io.MultiWriter(c, meter{e, j}), zeros{}, sample); err != nil {
		return err
	}
	if err := expect(c, 1); err != nil {
		return err
	}
	e.mu.Lock()
	j.Up = sample / seconds(ticks()-t)
	e.mu.Unlock()
	e.stage(j, "下载测速")
	t = ticks()
	if _, err := io.CopyN(meter{e, j}, c, sample); err != nil {
		return err
	}
	e.mu.Lock()
	j.Down = sample / seconds(ticks()-t)
	e.mu.Unlock()
	return nil
}
func (e *Engine) send(j *task, c net.Conn, f *os.File) error {
	c.SetDeadline(time.Now().Add(100 * time.Second))
	if err := offer(c, header{"file", j.Name, j.Size}); err != nil {
		return err
	}
	e.stage(j, "等待对方接收")
	if err := expect(c, 1); err != nil {
		return err
	}
	e.stage(j, "传输中")
	hash := sha256.New()
	buf := make([]byte, 128<<10)
	for left := j.Size; left > 0; {
		e.mu.Lock()
		paused, active := j.Paused, j.Active
		e.mu.Unlock()
		if !active {
			return net.ErrClosed
		}
		if paused {
			if err := binary.Write(c, binary.BigEndian, uint32(0)); err != nil {
				return err
			}
			time.Sleep(time.Second)
			c.SetDeadline(time.Now().Add(time.Minute))
			continue
		}
		n, err := io.ReadFull(f, buf[:min(int64(len(buf)), left)])
		if err != nil {
			return err
		}
		c.SetDeadline(time.Now().Add(time.Minute))
		if err = binary.Write(c, binary.BigEndian, uint32(n)); err != nil {
			return err
		}
		if _, err = c.Write(buf[:n]); err != nil {
			return err
		}
		hash.Write(buf[:n])
		left -= int64(n)
		e.progress(j, n)
	}
	if _, err := c.Write(hash.Sum(nil)); err != nil {
		return err
	}
	return expect(c, 2)
}
func (e *Engine) receive(j *task, c net.Conn, dir string) error {
	dest := filepath.Join(dir, j.Name)
	if _, err := os.Lstat(dest); !os.IsNotExist(err) {
		return errors.New("目标文件已存在或不可写，未覆盖")
	}
	f, err := os.CreateTemp(dir, ".netdock-*.part")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	defer f.Close()
	if err = reply(c, 1); err != nil {
		return err
	}
	e.stage(j, "传输中")
	hash := sha256.New()
	dst := io.MultiWriter(f, hash, meter{e, j})
	for left := j.Size; left > 0; {
		c.SetDeadline(time.Now().Add(time.Minute))
		var n uint32
		if err = binary.Read(c, binary.BigEndian, &n); err != nil {
			return err
		}
		if n > 128<<10 || int64(n) > left {
			return errors.New("分块大小异常")
		}
		if n == 0 {
			continue
		}
		if _, err = io.CopyN(dst, c, int64(n)); err != nil {
			return err
		}
		left -= int64(n)
	}
	var sum [32]byte
	if _, err = io.ReadFull(c, sum[:]); err != nil {
		return err
	}
	if string(sum[:]) != string(hash.Sum(nil)) {
		return errors.New("SHA-256 不一致，已丢弃临时文件")
	}
	if err = f.Close(); err != nil {
		return err
	}
	if err = os.Link(f.Name(), dest); err != nil {
		return fmt.Errorf("无法无覆盖保存，请选择支持硬链接的本地目录：%w", err)
	}
	return reply(c, 2)
}
