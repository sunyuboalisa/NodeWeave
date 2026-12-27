package control

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

func ValidName(s string) bool {
	return utf8.ValidString(s) && utf8.RuneCountInString(s) <= 24 && strings.IndexFunc(s, func(r rune) bool { return unicode.IsControl(r) || unicode.In(r, unicode.Cf, unicode.Zl, unicode.Zp) }) < 0
}
