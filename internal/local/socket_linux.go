package local

import (
	"fmt"
	"net"
	"os"
	"time"
)

func connect() (net.Conn, error) {
	c, e := net.DialTimeout("unix", fmt.Sprintf("/run/netdock-%d.sock", os.Getuid()), 2*time.Second)
	if e != nil {
		return nil, fmt.Errorf("无法连接 NetDock 后台，请检查 netdock@%d.socket: %w", os.Getuid(), e)
	}
	return c, nil
}
