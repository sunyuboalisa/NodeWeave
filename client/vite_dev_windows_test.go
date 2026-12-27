//go:build dev && vitetest

package main

import (
	"bufio"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func TestViteOwner(t *testing.T) {
	if os.Getenv("VITE_TEST_CHILD") == "1" {
		closeJob, e := startFrontend()
		if e != nil {
			t.Fatal(e)
		}
		defer closeJob()
		fmt.Println("ready")
		bufio.NewReader(os.Stdin).ReadByte()
		return
	}
	for _, hard := range []bool{true, false} {
		cmd := exec.Command(os.Args[0], "-test.run=^TestViteOwner$")
		cmd.Env = append(os.Environ(), "VITE_TEST_CHILD=1", "NETDOCK_MANAGE_VITE=1")
		in, _ := cmd.StdinPipe()
		out, _ := cmd.StdoutPipe()
		cmd.Stderr = os.Stderr
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		defer cmd.Process.Kill()
		line, _ := bufio.NewReader(out).ReadString('\n')
		if strings.TrimSpace(line) != "ready" {
			t.Fatal(line)
		}
		for _, file := range []string{"@vite/client", "TunnelPanel.tsx", "style.css"} {
			res, e := http.Get("http://127.0.0.1:5173/" + file)
			if e != nil {
				t.Fatal(e)
			}
			data, e := io.ReadAll(res.Body)
			res.Body.Close()
			if e != nil || res.StatusCode != 200 || len(data) == 0 {
				t.Fatal(file, res.StatusCode, e)
			}
			if file == "TunnelPanel.tsx" && !strings.Contains(string(data), "import.meta.hot") {
				t.Fatal("missing HMR")
			}
		}
		if hard {
			cmd.Process.Kill()
		} else {
			in.Close()
		}
		err := cmd.Wait()
		if !hard && err != nil {
			t.Fatal(err)
		}
		for i := 0; i < 50; i++ {
			l, e := net.Listen("tcp4", "127.0.0.1:5173")
			if e == nil {
				l.Close()
				break
			}
			if i == 49 {
				t.Fatal(e)
			}
			time.Sleep(100 * time.Millisecond)
		}
		t.Log("dev server released, forced =", hard)
	}
}
