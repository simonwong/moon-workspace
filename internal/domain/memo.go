package domain

import (
	"net/url"
	"regexp"
	"strings"

	"golang.org/x/net/idna"
)

// 项目资料：链接和说明。说明存的是原样的字，认得链接、列表、加粗，别的照写照显示。

// Link 是一个地址，可以起名字。
type Link struct {
	URL  string `json:"url"`
	Name string `json:"name,omitempty"`
}

const (
	// MaxLinks 是一个项目最多几个链接
	MaxLinks = 12
	// MaxMemo 是说明最多几个字
	MaxMemo = 5000
)

var (
	scheme   = regexp.MustCompile(`(?i)^[a-z][a-z\d+.-]*:`)
	hostPort = regexp.MustCompile(`^[^:/]+\.[^:/]+:\d+(/|$)`)
	repoHost = regexp.MustCompile(`^(www\.)?(github|gitlab)\.com$`)
)

// WebURL 只认网页地址。省了 https:// 的补上，认不出就是空的。
func WebURL(text string) string {
	t := Trim(text)
	if t == "" || strings.ContainsFunc(t, isSpace) {
		return ""
	}
	if !scheme.MatchString(t) || hostPort.MatchString(t) {
		t = "https://" + t
	}
	u, err := url.Parse(t)
	if err != nil || u.User != nil {
		return ""
	}
	u.Scheme = strings.ToLower(u.Scheme)
	if u.Scheme != "https" && u.Scheme != "http" {
		return ""
	}
	u.Host = strings.ToLower(u.Host)
	host, err := idna.Lookup.ToASCII(u.Hostname())
	if err != nil {
		return ""
	}
	if port := u.Port(); port != "" {
		host += ":" + port
	}
	u.Host = host
	// “随便写的”也能凑成一个地址，没有点又不是本机的不算
	if h := u.Hostname(); !strings.Contains(h, ".") && h != "localhost" {
		return ""
	}
	if (u.Scheme == "https" && u.Port() == "443") || (u.Scheme == "http" && u.Port() == "80") {
		u.Host = u.Hostname()
	}
	if u.Path == "" {
		u.Path = "/"
	}
	return u.String()
}

// Repo：是代码仓库就返回 owner/repo。
func (l Link) Repo() string {
	u, err := url.Parse(l.URL)
	if err != nil || !repoHost.MatchString(u.Hostname()) {
		return ""
	}
	path := strings.FieldsFunc(u.Path, func(r rune) bool { return r == '/' })
	if len(path) < 2 {
		return ""
	}
	return path[0] + "/" + path[1]
}

// Label：没起名字的，从地址里看得出是哪儿。仓库要写明是仓库：只写 owner/repo，三个没见过的人里有两个拿不准。
func (l Link) Label() string {
	if l.Name != "" {
		return l.Name
	}
	if r := l.Repo(); r != "" {
		return "仓库 " + r
	}
	u, err := url.Parse(l.URL)
	if err != nil {
		return l.URL
	}
	return strings.TrimPrefix(u.Hostname(), "www.")
}

// Span 是一小段字。
type Span struct {
	Text string
	Bold bool
	URL  string
}

// Block 是一段，或者一个列表。List 是“•”或“1.”，空的就只有一段。
type Block struct {
	List  string
	Items [][]Span
}

var (
	inline  = regexp.MustCompile(`\*\*([^*\n]+)\*\*|\[([^\]\n]+)\]\((https?://[^\s)]+)\)|(https?://[^\s<>"'，。；、！？）】」』]+)`)
	endMark = regexp.MustCompile(`[.,;:!?)]+$`)
	bullet  = regexp.MustCompile(`^(?:([-*•])|\d{1,3}[.、])\s+(.+)$`)
)

func spansOf(text string) []Span {
	var out []Span
	at := 0
	for _, m := range inline.FindAllStringSubmatchIndex(text, -1) {
		g := func(i int) string {
			if m[2*i] < 0 {
				return ""
			}
			return text[m[2*i]:m[2*i+1]]
		}
		bold, name, to, bare := g(1), g(2), g(3), g(4)
		// 句子末尾的标点不算在网址里
		short := endMark.ReplaceAllString(bare, "")
		link := ""
		if to != "" {
			link = WebURL(to)
		} else if bare != "" {
			link = WebURL(short)
		}
		if bold == "" && link == "" {
			continue
		}
		if m[0] > at {
			out = append(out, Span{Text: text[at:m[0]]})
		}
		at = m[1]
		switch {
		case bold != "":
			out = append(out, Span{Text: bold, Bold: true})
		case name != "":
			out = append(out, Span{Text: name, URL: link})
		default:
			out = append(out, Span{Text: short, URL: link})
			at = m[0] + len(short)
		}
	}
	if at < len(text) {
		out = append(out, Span{Text: text[at:]})
	}
	return out
}

// ParseMemo 拆开说明：连着的“- ”是一个列表，“1. ”也是；空行只用来分开。
func ParseMemo(text string) []Block {
	var out []Block
	open := ""
	for raw := range strings.SplitSeq(text, "\n") {
		line := Trim(raw)
		if line == "" {
			open = ""
			continue
		}
		m := bullet.FindStringSubmatch(line)
		if m == nil {
			open = ""
			out = append(out, Block{Items: [][]Span{spansOf(line)}})
			continue
		}
		list := "1."
		if m[1] != "" {
			list = "•"
		}
		if open != list {
			open = list
			out = append(out, Block{List: list})
		}
		b := &out[len(out)-1]
		b.Items = append(b.Items, spansOf(m[2]))
	}
	return out
}
