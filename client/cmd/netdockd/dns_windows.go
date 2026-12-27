package main

import (
	"context"
	"golang.org/x/sys/windows"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"
)

func configureDNS(on bool) error {
	sys, e := windows.GetSystemDirectory()
	if e != nil {
		return e
	}
	script := `$ErrorActionPreference='Stop'
 Import-Module "$env:SystemRoot\System32\WindowsPowerShell\v1.0\Modules\DnsClient\DnsClient.psd1"
 $rules=@(Get-DnsClientNrptRule | Where-Object { $_.Namespace -contains '.netdock' })
 $owned=@($rules | Where-Object { $_.Comment -eq 'NetDock managed DNS v1' -and @($_.Namespace).Count -eq 1 -and $_.NameServers -eq '127.77.53.53' })
 `
	if on {
		script += `if($rules.Count -ne $owned.Count){throw 'namespace conflict'}
 if(!$owned.Count){Add-DnsClientNrptRule -Namespace '.netdock' -NameServers '127.77.53.53' -Comment 'NetDock managed DNS v1' -DisplayName 'NetDock'}`
	} else {
		script += `foreach($rule in $owned){ Remove-DnsClientNrptRule -Name $rule.Name -Force }`
	}
	ctx, cancel := context.WithTimeout(context.Background(), 7*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, filepath.Join(sys, "WindowsPowerShell", "v1.0", "powershell.exe"), "-NoProfile", "-NonInteractive", "-Command", script)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	return cmd.Run()
}
