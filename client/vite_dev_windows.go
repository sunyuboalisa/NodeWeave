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
	"unsafe"

	"golang.org/x/sys/windows"
)

// A private job covers Vite and its workers even when Delve forcibly ends
// the debuggee and Go defers never run. Never attach to a shared Vite server.
func startFrontend() (func(), error) {
	if os.Getenv("NETDOCK_MANAGE_VITE") != "1" {
		return func() {}, nil
	}
	job, e := windows.CreateJobObject(nil, nil)
	if e != nil {
		return nil, e
	}
	ok := false
	defer func() {
		if !ok {
			windows.CloseHandle(job)
		}
	}()
	var limits windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	limits.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE | windows.JOB_OBJECT_LIMIT_JOB_MEMORY
	limits.JobMemoryLimit = 1536 << 20
	if _, e = windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&limits)), uint32(unsafe.Sizeof(limits))); e != nil {
		return nil, e
	}
	if os.Getenv("NETDOCK_COORDINATOR") == "1" {
		if e := launchCoordinator(job); e != nil {
			return nil, e
		}
	}
	cmd := exec.Command("node", "--max-old-space-size=768", "debug-vite.mjs")
	cmd.Dir = "frontend"
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	cmd.Stderr = os.Stderr
	input, e := cmd.StdinPipe()
	if e != nil {
		return nil, e
	}
	defer func() {
		if !ok {
			input.Close()
		}
	}()
	output, e := cmd.StdoutPipe()
	if e != nil {
		return nil, e
	}
	if e = cmd.Start(); e != nil {
		return nil, e
	}
	proc, e := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, uint32(cmd.Process.Pid))
	if e == nil {
		e = windows.AssignProcessToJobObject(job, proc)
		windows.CloseHandle(proc)
	}
	if e != nil {
		cmd.Process.Kill()
		cmd.Wait()
		return nil, fmt.Errorf("Vite job: %w", e)
	}
	ready := make(chan error, 1)
	go func() {
		scanner := bufio.NewScanner(output)
		started := false
		for scanner.Scan() {
			if !started && scanner.Text() == "NETDOCK_VITE_READY" {
				started = true
				ready <- nil
				continue
			}
			fmt.Fprintln(os.Stderr, scanner.Text())
		}
		err := cmd.Wait()
		if !started {
			ready <- fmt.Errorf("Vite 启动失败，请检查端口 5173 和前端依赖 (%v)", err)
		} else if err != nil {
			fmt.Fprintln(os.Stderr, "Vite stopped:", err)
		}
	}()
	// The launcher waits for this byte before importing Vite or spawning workers.
	if _, e = input.Write([]byte("1")); e != nil {
		return nil, e
	}
	select {
	case e = <-ready:
		if e != nil {
			return nil, e
		}
	case <-time.After(30 * time.Second):
		return nil, errors.New("Vite 启动超时")
	}
	ok = true
	return func() { input.Close(); windows.CloseHandle(job) }, nil
}
