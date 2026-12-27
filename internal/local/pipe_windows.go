package local

import (
	"errors"
	"github.com/Microsoft/go-winio"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"

	"net"

	"os/user"
	"time"
)

func Owner() (string, error) {
	u, e := user.Current()
	if e != nil {
		return "", e
	}
	return u.Uid, nil
}
func Name(sid string) string    { return "NetDock-v2-" + sid }
func address(sid string) string { return `\\.\pipe\` + Name(sid) }
func Listen(sid string) (net.Listener, error) {
	parsed, e := windows.StringToSid(sid)
	if e != nil || parsed.String() != sid {
		return nil, errors.New("invalid owner")
	}
	return winio.ListenPipe(address(sid), &winio.PipeConfig{SecurityDescriptor: "D:P(A;;GA;;;SY)(A;;GRGW;;;" + sid + ")"})
}

// Query only needs read permission, unlike mgr.OpenService (all access).
func Query(sid string) (svc.Status, error) {
	var zero svc.Status
	scm, e := windows.OpenSCManager(nil, nil, windows.SC_MANAGER_CONNECT)
	if e != nil {
		return zero, e
	}
	defer windows.CloseServiceHandle(scm)
	name, e := windows.UTF16PtrFromString(Name(sid))
	if e != nil {
		return zero, e
	}
	h, e := windows.OpenService(scm, name, windows.SERVICE_QUERY_STATUS)
	if e != nil {
		return zero, e
	}
	s := mgr.Service{Name: Name(sid), Handle: h}
	defer s.Close()
	return s.Query()
}
func trusted(conn net.Conn, sid string) error {
	f, ok := conn.(interface{ Fd() uintptr })
	if !ok {
		return errors.New("无法检查管道")
	}
	var pid uint32
	if e := windows.GetNamedPipeServerProcessId(windows.Handle(f.Fd()), &pid); e != nil {
		return e
	}
	st, e := Query(sid)
	if e != nil {
		return e
	}
	if st.State != svc.Running || pid == 0 || pid != st.ProcessId {
		return errors.New("后台身份校验失败")
	}
	return nil
}
func connect() (net.Conn, error) {
	sid, e := Owner()
	if e != nil {
		return nil, e
	}
	timeout := 500 * time.Millisecond
	c, e := winio.DialPipe(address(sid), &timeout)
	if e != nil {
		return nil, errors.New("未连接到 NetDock 服务")
	}
	if e = trusted(c, sid); e != nil {
		c.Close()
		return nil, e
	}
	return c, nil
}
