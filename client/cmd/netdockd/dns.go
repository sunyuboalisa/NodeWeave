package main

import "netdock/internal/vdns"

var dnsWarning string

func startDNS() func() {
	stop, e := vdns.Local.Start()
	if e == nil {
		if configureDNS(true) == nil {
			return func() { configureDNS(false); stop() }
		}
		stop()
	}
	dnsWarning = "虚拟 DNS 不可用，请检查本机 DNS 端口和分域设置。"
	return func() {}
}
