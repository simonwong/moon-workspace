package domain

import (
	"regexp"
	"strings"
	"time"
	"unicode/utf16"

	"github.com/dlclark/regexp2"
)

// 这个包里的规则是从 TypeScript 搬过来的，已经存下的数据也是那边写的，所以几处算法要和它一致。

// Len 是一段话有几个字，和存数据时的算法一样（UTF-16）。
func Len(s string) int { return len(utf16.Encode([]rune(s))) }

func isSpace(r rune) bool {
	switch r {
	case '\t', '\n', '\v', '\f', '\r', ' ', 0xa0, 0x1680, 0x2028, 0x2029, 0x202f, 0x205f, 0x3000, 0xfeff:
		return true
	}
	return r >= 0x2000 && r <= 0x200a
}

// Trim 去掉两头的空白，全角空格也算。
func Trim(s string) string    { return strings.TrimFunc(s, isSpace) }
func trimEnd(s string) string { return strings.TrimRightFunc(s, isSpace) }

// Clip 最多留 n 个字，多的换成省略号。
func Clip(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return trimEnd(string(r[:n])) + "…"
	}
	return s
}

// pattern 是一条正则。标准库的不认“前面不能是”“后面不能是”，中文断句离不开它们
type pattern struct{ re *regexp2.Regexp }

var digit = regexp.MustCompile(`\[[^\]]*\]|\\d`)

func re(s string) pattern {
	s = digit.ReplaceAllStringFunc(s, func(m string) string {
		if m == `\d` {
			return "[0-9]"
		}
		return strings.ReplaceAll(m, `\d`, "0-9")
	})
	// 那边的 $ 只认结尾，这里的还认结尾的换行以前
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		switch {
		case s[i] == '\\':
			b.WriteByte(s[i])
			i++
			b.WriteByte(s[i])
		case s[i] == '$':
			b.WriteString(`\z`)
		default:
			b.WriteByte(s[i])
		}
	}
	p := regexp2.MustCompile(b.String(), regexp2.None)
	p.MatchTimeout = time.Second
	return pattern{p}
}

// found 是对上的那一段。at 按字数，不按字节
type found struct {
	at     int
	text   string
	groups []string
}

// g 是第几个括号里的，没有就是空的
func (f *found) g(i int) string {
	if f == nil || i >= len(f.groups) {
		return ""
	}
	return f.groups[i]
}

func (p pattern) find(s string) *found {
	m, err := p.re.FindStringMatch(s)
	if err != nil || m == nil {
		return nil
	}
	f := &found{at: m.Index, text: m.String()}
	for _, g := range m.Groups() {
		f.groups = append(f.groups, g.String())
	}
	return f
}
func (p pattern) test(s string) bool { return p.find(s) != nil }

// cut 去掉头一处对上的
func (p pattern) cut(s string) string {
	f := p.find(s)
	if f == nil {
		return s
	}
	r := []rune(s)
	return string(r[:f.at]) + string(r[f.at+len([]rune(f.text)):])
}
