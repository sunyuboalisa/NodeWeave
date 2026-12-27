// Package direct runs bounded transfers on a specific tunnel address.
package direct

import (
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"sync"
	"time"
)

const port = 51821
const limit = 4

type Job struct {
	ID                            int
	IP, Kind, Name, Stage, Detail string
	Size, Done                    int64
	Speed, Up, Down, RTT          float64
	Active, Pending, Paused       bool
}
type task struct {
	Job
	conn     net.Conn
	decision chan string
	last     time.Time
	base     int64
}
type Snapshot struct {
	Jobs    []Job
	Problem string
}
type Engine struct {
	mu       sync.Mutex
	listener net.Listener
	ip       string
	peers    map[string]string
	jobs     []*task
	next     int
	slots    chan struct{}
	attempts map[string]time.Time
	problem  string
}

func (e *Engine) HasPeer(ip string) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	_, ok := e.peers[ip]
	return ok
}
func (e *Engine) Update(ip string, peers map[string]string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.ip != ip {
		if e.listener != nil {
			e.listener.Close()
			e.listener = nil
		}
		e.ip = ip
		e.problem = ""
		for _, j := range e.jobs {
			if j.Active {
				e.cancel(j)
			}
		}
		e.attempts = make(map[string]time.Time)
	}
	for _, j := range e.jobs {
		if key, ok := peers[j.IP]; j.Active && (!ok || key != e.peers[j.IP]) {
			e.cancel(j)
		}
	}
	e.peers = peers
	if ip == "" || e.listener != nil {
		return
	}
	l, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.ParseIP(ip), Port: port})
	if err != nil {
		e.problem = "无法监听虚拟网卡 TCP 51821：" + err.Error()
		return
	}
	e.problem = ""
	e.listener = l
	if e.slots == nil {
		e.slots = make(chan struct{}, 8)
	}
	go e.accept(l)
}
func (e *Engine) accept(l net.Listener) {
	for {
		c, err := l.Accept()
		if err != nil {
			return
		}
		select {
		case e.slots <- struct{}{}:
			go func() { defer func() { <-e.slots; c.Close() }(); e.incoming(l, c) }()
		default:
			c.Close()
		}
	}
}
func (e *Engine) Snapshot() Snapshot {
	e.mu.Lock()
	defer e.mu.Unlock()
	out := Snapshot{Jobs: []Job{}, Problem: e.problem}
	for _, j := range e.jobs {
		v := j.Job
		if !v.Active || v.Paused || time.Since(j.last) > 2*time.Second {
			v.Speed = 0
		}
		out.Jobs = append(out.Jobs, v)
	}
	return out
}
func (e *Engine) add(ip, kind, name string, size int64) (*task, error) {
	if _, ok := e.peers[ip]; !ok || e.listener == nil {
		return nil, errors.New("节点已离开或本机传输服务未就绪")
	}
	active := 0
	kept := []*task{}
	for _, j := range e.jobs {
		if j.Active {
			active++
			if j.IP == ip && j.Kind == kind {
				return nil, errors.New("该节点已有同类任务")
			}
		}
		if j.Active || len(kept) < 19 {
			kept = append(kept, j)
		}
	}
	if active >= limit {
		return nil, errors.New("最多同时进行四个任务")
	}
	e.next++
	j := &task{Job: Job{ID: e.next, IP: ip, Kind: kind, Name: name, Size: size, Active: true, Stage: "正在连接"}, decision: make(chan string, 1)}
	e.jobs = append([]*task{j}, kept...)
	return j, nil
}
func (e *Engine) cancel(j *task) {
	j.Active = false
	j.Pending = false
	j.Paused = false
	j.Stage = "已取消"
	if j.conn != nil {
		j.conn.Close()
	}
	select {
	case j.decision <- "":
	default:
	}
}
func (e *Engine) Action(id int, act, dir string) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	for _, j := range e.jobs {
		if j.ID != id || !j.Active {
			continue
		}
		switch act {
		case "cancel":
			e.cancel(j)
		case "answer":
			if !j.Pending {
				return errors.New("请求已失效")
			}
			j.Pending = false
			j.decision <- dir
		case "pause":
			if j.Kind != "send" || j.Stage != "传输中" {
				return errors.New("当前无法暂停")
			}
			j.Paused = !j.Paused
		default:
			return errors.New("未知操作")
		}
		return nil
	}
	return errors.New("任务已结束")
}
func (e *Engine) finish(j *task, err error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if !j.Active {
		return
	}
	j.Active = false
	j.Pending = false
	j.Paused = false
	if err != nil {
		j.Stage = "未完成"
		j.Detail = err.Error()
		return
	}
	j.Stage = "已完成"
	if j.Kind != "test" {
		j.Detail = "SHA-256 校验通过"
	}
}
func (e *Engine) Start(ip, path string) error {
	var f *os.File
	kind, name, size := "test", "双向测速", int64(2*sample)
	if path != "" {
		var err error
		f, err = os.Open(path)
		if err != nil {
			return err
		}
		info, err := f.Stat()
		if err != nil || !info.Mode().IsRegular() {
			f.Close()
			return errors.New("请选择普通文件")
		}
		kind, name, size = "send", filepath.Base(path), info.Size()
	}
	e.mu.Lock()
	j, err := e.add(ip, kind, name, size)
	local := e.ip
	e.mu.Unlock()
	if err != nil {
		if f != nil {
			f.Close()
		}
		return err
	}
	go func() {
		if f != nil {
			defer f.Close()
		}
		d := net.Dialer{LocalAddr: &net.TCPAddr{IP: net.ParseIP(local)}, Timeout: 6 * time.Second}
		c, er := d.Dial("tcp4", net.JoinHostPort(ip, fmt.Sprint(port)))
		if er != nil {
			e.finish(j, fmt.Errorf("连接 %s:51821 失败，请检查对端桌面客户端及 NetDock 网卡入站阻止规则。系统详情：%w", ip, er))
			return
		}
		defer c.Close()
		e.mu.Lock()
		j.conn = c
		active := j.Active
		e.mu.Unlock()
		if !active {
			return
		}
		if f == nil {
			er = e.test(j, c)
		} else {
			er = e.send(j, c, f)
		}
		e.finish(j, er)
	}()
	return nil
}
