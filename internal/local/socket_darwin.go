package local

import (
	"fmt"
	"net"
	"os"
	"time"
)

func connect() (net.Conn, error) {
	return net.DialTimeout("unix", fmt.Sprintf("/var/run/nodeweave-%d.sock", os.Getuid()), 2*time.Second)
}
