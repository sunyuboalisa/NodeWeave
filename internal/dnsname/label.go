package dnsname

import "regexp"

var label = regexp.MustCompile("^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$")
var reserved = regexp.MustCompile("^node-[0-9]+$")

func ValidLabel(s string) bool { return label.MatchString(s) && !reserved.MatchString(s) }
func IsReserved(s string) bool { return reserved.MatchString(s) }
