//go:build dev

package main

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"syscall"
	"time"

	"golang.org/x/sys/windows"
)

// Run the coordinator in the debug session's job, so forced debugger exits
// cannot leave the signal port occupied.
func launchCoordinator(job windows.Handle) error {
	cmd := exec.Command("../.tools/coordinator-dev.exe", "-config", "../coordinator.json", "-managed")
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	cmd.Stderr = os.Stderr
	in, e := cmd.StdinPipe()
	if e != nil {
		return e
	}
	defer in.Close()
	out, e := cmd.StdoutPipe()
	if e != nil {
		return e
	}
	if e = cmd.Start(); e != nil {
		return e
	}
	p, e := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, uint32(cmd.Process.Pid))
	if e == nil {
		e = windows.AssignProcessToJobObject(job, p)
		windows.CloseHandle(p)
	}
	if e != nil {
		cmd.Process.Kill()
		cmd.Wait()
		return e
	}
	result := make(chan error, 1)
	go func() {
		scanner := bufio.NewScanner(out)
		announced := false
		for scanner.Scan() {
			if scanner.Text() == "NETDOCK_SIGNAL_READY" && !announced {
				announced = true
				result <- nil
			}
		}
		err := cmd.Wait()
		if !announced {
			result <- fmt.Errorf("信令启动失败，请查看上方配置或端口错误 (%v)", err)
		} else {
			fmt.Fprintln(os.Stderr, "信令进程已退出", err)
		}
	}()
	if _, e = in.Write([]byte{1}); e != nil {
		return e
	}
	select {
	case e := <-result:
		return e
	case <-time.After(15 * time.Second):
		return errors.New("信令服务器启动超时")
	}
}
