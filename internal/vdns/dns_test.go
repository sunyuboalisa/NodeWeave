package vdns

import (
	d "golang.org/x/net/dns/dnsmessage"
	"testing"
)

func TestZone(t *testing.T) {
	var z Zone
	check := func(n string, code d.RCode, ip string) {
		t.Helper()
		q := d.Message{Questions: []d.Question{{Name: d.MustNewName(n + "."), Type: d.TypeA, Class: d.ClassINET}}}
		b, e := q.Pack()
		if e != nil {
			t.Fatal(e)
		}
		var a d.Message
		if e = a.Unpack(z.answer(b)); e != nil || a.RCode != code {
			t.Fatal(n, e, a.RCode)
		}
		if ip != "" && (len(a.Answers) != 1 || a.Answers[0].Body.(*d.AResource).A != [4]byte{10, 66, 1, 1}) {
			t.Fatal(a)
		}
	}
	add := func(id int, ip string) { z.Update(id, []string{ip}, map[string]string{ip: "Lab"}) }
	add(1, "10.66.1.1")
	check("LAB.netdock", 0, "yes")
	check("lab.example", d.RCodeRefused, "")
	add(2, "10.66.2.2")
	check("lab.netdock", d.RCodeNameError, "")
	check("lab.n1.netdock", 0, "yes")
	z.Update(1, nil, nil)
	check("node-1.n1.netdock", d.RCodeNameError, "")
}
