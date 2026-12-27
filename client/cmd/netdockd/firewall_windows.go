package main

import (
	"context"
	"fmt"
	"golang.org/x/sys/windows"
	"net/netip"
	"netdock/internal/control"
	"netdock/internal/tunnel"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"
)

// Only numeric adapter IDs and validated tunnel addresses enter the command.
// Never change user-created firewall rules or access on physical adapters.
func roomFirewall(id int, ip, cidr string) error {
	if id < 1 || id > 254 {
		return fmt.Errorf("invalid network")
	}
	sys, e := windows.GetSystemDirectory()
	if e != nil {
		return e
	}
	name := fmt.Sprintf("NetDock-Mesh-%d-Transfer", id)
	script := fmt.Sprintf("$ErrorActionPreference='Stop'; Import-Module '%s'; Get-NetFirewallRule -Name '%s' -ErrorAction SilentlyContinue | Where-Object Group -eq 'NetDock Mesh' | Remove-NetFirewallRule;", filepath.Join(sys, "WindowsPowerShell", "v1.0", "Modules", "NetSecurity", "NetSecurity.psd1"), name)
	if ip != "" {
		block, err := control.ParseSubnet(cidr)
		addr, e := netip.ParseAddr(ip)
		if err != nil || e != nil || !block.Contains(addr) {
			return fmt.Errorf("invalid subnet")
		}

		script += fmt.Sprintf("New-NetFirewallRule -Name '%s' -Group 'NetDock Mesh' -DisplayName '%s' -Profile Any -InterfaceAlias '%s' -LocalAddress '%s' -RemoteAddress '%s' -Direction Inbound -Protocol TCP -LocalPort 51821 -Action Allow | Out-Null", name, name, tunnel.AdapterName(id), addr, block)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 9*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, filepath.Join(sys, "WindowsPowerShell", "v1.0", "powershell.exe"), "-NoProfile", "-NonInteractive", "-Command", script)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	return cmd.Run()
}
