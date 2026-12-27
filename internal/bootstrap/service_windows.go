// Package bootstrap owns Windows service setup. Only the installer path runs elevated.
package bootstrap

import (
	"crypto/sha256"
	"embed"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"time"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"
	"netdock/internal/local"
)

//go:embed assets/*
var payload embed.FS

const dllHash = "e5da8447dc2c320edc0fc52fa01885c103de8c118481f683643cacc3220dafce"

func wide(s string) *uint16 { p, _ := windows.UTF16PtrFromString(s); return p }

func elevate(operation, sid string) error {
	exe, e := os.Executable()
	if e != nil {
		return e
	}
	return windows.ShellExecute(0, wide("runas"), wide(exe), wide(operation+" "+sid), nil, windows.SW_HIDE)
}
func Ensure() error {
	sid, e := local.Owner()
	if e != nil {
		return e
	}
	return ensure(func() (svc.Status, error) { return local.Query(sid) }, func() error {
		if err := controlService(sid, false); err == nil {
			return nil
		}
		return elevate("--install-service", sid)
	}, time.Sleep)
}
func ensure(query func() (svc.Status, error), install func() error, sleep func(time.Duration)) error {
	st, e := query()
	if e != nil && !errors.Is(e, windows.ERROR_SERVICE_DOES_NOT_EXIST) {
		return e
	}
	if st.State == svc.Running {
		return nil
	}
	if st.State != svc.StartPending {
		if e = install(); e != nil {
			return fmt.Errorf("未能启动服务，请重试并确认 Windows 授权：%w", e)
		}
	}
	for i := 0; i < 80; i++ {
		sleep(250 * time.Millisecond)
		if st, e = query(); e == nil && st.State == svc.Running {
			return nil
		}
	}
	return errors.New("等待服务超时，请检查 Windows 服务状态后重试")
}

// HandleCommand runs before any webview or IPC code.
func HandleCommand(args []string) bool {
	if len(args) < 2 || (args[1] != "--install-service" && args[1] != "--stop-service" && args[1] != "--uninstall-service") {
		return false
	}
	sid, e := local.Owner()
	if len(args) == 3 {
		sid = args[2]
	}
	parsed, err := windows.StringToSid(sid)
	if e != nil || err != nil || parsed.String() != sid {
		return true
	}
	if !windows.GetCurrentProcessToken().IsElevated() {
		if len(args) == 3 {
			e = errors.New("需要管理员权限")
		} else {
			e = elevate(args[1], sid)
		}
	} else {
		e = configure(sid, args[1])
	}
	if e != nil {
		windows.MessageBox(0, wide(e.Error()), wide("NetDock 服务"), windows.MB_ICONERROR)
	}
	return true
}
func configure(sid string, operation string) error {
	remove := operation == "--uninstall-service"
	stopping := operation == "--stop-service"
	root, e := windows.KnownFolderPath(windows.FOLDERID_ProgramFiles, 0)
	if e != nil {
		return e
	}
	name := local.Name(sid)
	dir := filepath.Join(root, name)
	exe := filepath.Join(dir, "netdockd.exe")
	scm, e := mgr.Connect()
	if e != nil {
		return e
	}
	defer scm.Disconnect()
	s, e := scm.OpenService(name)
	if e == nil {
		defer s.Close()
		cfg, e := s.Config()
		if e != nil {
			return e
		}
		if cfg.BinaryPathName != syscall.EscapeArg(exe)+" "+sid {
			return errors.New("服务路径异常，已中止操作")
		}
		if remove {
			return uninstall(s, dir)
		}
		if e = grantControl(s, sid); e != nil {
			return e
		}
		if stopping {
			return sendStop(s)
		}
		return start(s)
	}
	if !errors.Is(e, windows.ERROR_SERVICE_DOES_NOT_EXIST) {
		return e
	}
	if remove || stopping {
		return nil
	}
	// Never register a service pointing into a user-writable downloads directory.
	if e = stage(dir); e != nil {
		return e
	}
	s, e = scm.CreateService(name, exe, mgr.Config{StartType: mgr.StartAutomatic, DisplayName: "NetDock (" + sid + ")", Description: "NetDock 虚拟网络后台服务"}, sid)
	if e != nil {
		cleanup(dir)
		return e
	}
	defer s.Close()
	if e = grantControl(s, sid); e == nil {
		e = start(s)
	}
	if e != nil {
		if s.Delete() == nil {
			cleanup(dir)
		}
		return e
	}
	return nil
}
func start(s *mgr.Service) error {
	e := s.Start()
	if errors.Is(e, windows.ERROR_SERVICE_ALREADY_RUNNING) {
		return nil
	}
	return e
}
func stage(dir string) error {
	if e := os.Mkdir(dir, 0755); e != nil {
		return e
	}
	for _, name := range []string{"wintun.dll", "netdockd.exe"} {
		data, e := payload.ReadFile("assets/" + name)
		if e != nil {
			cleanup(dir)
			return e
		}
		if name == "wintun.dll" && fmt.Sprintf("%x", sha256.Sum256(data)) != dllHash {
			cleanup(dir)
			return errors.New("Wintun 校验失败")
		}
		if e = os.WriteFile(filepath.Join(dir, name), data, 0755); e != nil {
			cleanup(dir)
			return e
		}
	}
	return nil
}
func cleanup(dir string) error {
	for _, name := range []string{"netdockd.exe", "wintun.dll"} {
		if e := os.Remove(filepath.Join(dir, name)); e != nil && !errors.Is(e, os.ErrNotExist) {
			return e
		}
	}
	return os.Remove(dir)
}
func uninstall(s *mgr.Service, dir string) error {
	st, e := s.Query()
	if e != nil {
		return e
	}
	if st.State != svc.Stopped && st.State != svc.StopPending {
		if _, e = s.Control(svc.Stop); e != nil {
			return e
		}
	}
	for i := 0; i < 80; i++ {
		st, e = s.Query()
		if e != nil {
			return e
		}
		if st.State == svc.Stopped {
			if e = s.Delete(); e != nil {
				return e
			}
			for n := 0; n < 20; n++ {
				if e = cleanup(dir); e == nil {
					return nil
				}
				time.Sleep(100 * time.Millisecond)
			}
			return e
		}
		time.Sleep(250 * time.Millisecond)
	}
	return errors.New("服务未停止，已保留文件")
}
