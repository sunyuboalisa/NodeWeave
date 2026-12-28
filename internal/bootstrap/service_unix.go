//go:build linux || darwin

package bootstrap

import "netdock/internal/local"

func HandleCommand([]string) bool { return false }
func Ensure() error               { _, e := local.Call(local.Message{Action: "status"}); return e }
func StopService() error          { _, e := local.Call(local.Message{Action: "shutdown"}); return e }
