package registry

import (
	"errors"
	"netdock/internal/control"
)

func defaults(p *control.CreationPolicy) error {
	if p.Mode == "" {
		p.Mode = "open"
	}
	if p.Limit == 0 {
		p.Limit = 8
	}
	if (p.Mode != "open" && p.Mode != "private" && p.Mode != "authorized") || p.Limit < 1 || p.Limit > 254 {
		return errors.New("无效的创建模式或设备配额")
	}
	if p.PrivateID != "" && !control.ValidID(p.PrivateID) {
		return errors.New("私有设备 ID 无效")
	}
	for _, id := range p.Allowed {
		if !control.ValidID(id) {
			return errors.New("创建授权 ID 格式错误")
		}
	}
	return nil
}
func (r *Registry) canCreate(id, admin string) bool {
	if id == "" {
		return false
	}
	switch r.Policy.Mode {
	case "open":
		return true
	case "private":
		return matches(admin, r.AdminToken) || matches(id, r.Policy.PrivateID)
	case "authorized":
		for _, allowed := range r.Policy.Allowed {
			if matches(id, allowed) {
				return true
			}
		}
	}
	return false
}
func canManage(m control.Room, token, admin string) bool {
	if m.Owner == "" {
		return matches(token, admin)
	}
	return matches(control.OwnerID(token), m.Owner)
}
