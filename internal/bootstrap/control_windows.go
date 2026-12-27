package bootstrap

import (
	"errors"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"
	"netdock/internal/local"
	"time"
)

// Grant this user start/stop, never permission to replace the service executable.
func grantControl(s *mgr.Service, sid string) error {
	user, e := windows.StringToSid(sid)
	if e != nil {
		return e
	}
	sd, e := windows.GetSecurityInfo(s.Handle, windows.SE_SERVICE, windows.DACL_SECURITY_INFORMATION)
	if e != nil {
		return e
	}
	acl, _, e := sd.DACL()
	if e != nil {
		return e
	}
	rule := windows.EXPLICIT_ACCESS{AccessPermissions: windows.SERVICE_START | windows.SERVICE_STOP | windows.SERVICE_QUERY_STATUS, AccessMode: windows.GRANT_ACCESS,
		Trustee: windows.TRUSTEE{TrusteeForm: windows.TRUSTEE_IS_SID, TrusteeType: windows.TRUSTEE_IS_USER, TrusteeValue: windows.TrusteeValueFromSID(user)}}
	updated, e := windows.ACLFromEntries([]windows.EXPLICIT_ACCESS{rule}, acl)
	if e != nil {
		return e
	}
	return windows.SetSecurityInfo(s.Handle, windows.SE_SERVICE, windows.DACL_SECURITY_INFORMATION, nil, nil, updated, nil)
}
func controlService(sid string, stop bool) error {
	scm, e := windows.OpenSCManager(nil, nil, windows.SC_MANAGER_CONNECT)
	if e != nil {
		return e
	}
	defer windows.CloseServiceHandle(scm)
	access := uint32(windows.SERVICE_START)
	if stop {
		access = windows.SERVICE_STOP
	}
	name := local.Name(sid)
	h, e := windows.OpenService(scm, wide(name), access)
	if e != nil {
		return e
	}
	s := mgr.Service{Handle: h, Name: name}
	defer s.Close()
	if !stop {
		return start(&s)
	}
	return sendStop(&s)
}
func sendStop(s *mgr.Service) error {
	_, e := s.Control(svc.Stop)
	if errors.Is(e, windows.ERROR_SERVICE_NOT_ACTIVE) {
		return nil
	}
	return e
}
func StopService() error {
	sid, e := local.Owner()
	if e != nil {
		return e
	}
	return stopAndWait(func() (svc.Status, error) { return local.Query(sid) }, func() error {
		e := controlService(sid, true)
		if errors.Is(e, windows.ERROR_ACCESS_DENIED) {
			return elevate("--stop-service", sid)
		}
		return e
	}, time.Sleep)
}
func stopAndWait(query func() (svc.Status, error), stop func() error, sleep func(time.Duration)) error {
	sent := false
	for i := 0; i < 100; i++ {
		st, e := query()
		if errors.Is(e, windows.ERROR_SERVICE_DOES_NOT_EXIST) {
			return nil
		}
		if e != nil {
			return e
		}
		switch st.State {
		case svc.Stopped:
			return nil
		case svc.StartPending, svc.StopPending:
		default:
			if !sent {
				if e = stop(); e != nil && !errors.Is(e, windows.ERROR_SERVICE_NOT_ACTIVE) {
					return e
				}
				sent = true
			}
		}
		sleep(200 * time.Millisecond)
	}
	return errors.New("未能确认 NetDock 服务已停止，请检查 Windows 服务状态后重试")
}
