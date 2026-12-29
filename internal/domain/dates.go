package domain

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

// When 是说到的时间：保留原话，另推算大概范围，本地日期 YYYY-MM-DD。
type When struct {
	Text string `json:"text"`
	From string `json:"from"`
	To   string `json:"to"`
}

// ToDay 是那一刻在本地的哪一天。
func ToDay(t time.Time) string { return t.Local().Format("2006-01-02") }

func fromDay(day string) time.Time {
	t, err := time.ParseInLocation("2006-01-02", day, time.Local)
	if err != nil {
		return time.Unix(0, 0)
	}
	return t
}

// Stamp 是存下来的时间写法。
func Stamp(t time.Time) string { return t.UTC().Format("2006-01-02T15:04:05.000Z") }

// At 读回存下来的时间。
func At(s string) time.Time {
	t, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		return time.Time{}
	}
	return t
}

// DayOf 是存下来的那个时间在本地的哪一天。
func DayOf(stamp string) string { return ToDay(At(stamp)) }

// dayStart 是那天零点，本地时间
func dayStart(day string) string { return Stamp(fromDay(day)) }

// AddDays 往后数几天。
func AddDays(day string, n int) string { return ToDay(fromDay(day).AddDate(0, 0, n)) }

// DaysBetween 是 b 比 a 晚几天，按本地日历日算。
func DaysBetween(a, b string) int {
	return int(math.Round(fromDay(b).Sub(fromDay(a)).Hours() / 24))
}

// MondayOf 是那一周的周一。
func MondayOf(day string) string {
	return AddDays(day, -((int(fromDay(day).Weekday()) + 6) % 7))
}

// DateLine 是“12 月 29 日 周二”。
func DateLine(now time.Time) string {
	now = now.Local()
	return fmt.Sprintf("%d 月 %d 日 周%s", now.Month(), now.Day(), string([]rune("日一二三四五六")[now.Weekday()]))
}

// DayText 是“12 月 29 日”。不是今年、又隔了半年以上的，写上年份，不然分不清是哪一年。
func DayText(day string, now time.Time) string {
	d := fromDay(day)
	year := ""
	if n := DaysBetween(day, ToDay(now)); d.Year() != now.Local().Year() && (n > 183 || n < -183) {
		year = fmt.Sprintf("%d 年 ", d.Year())
	}
	return fmt.Sprintf("%s%d 月 %d 日", year, d.Month(), d.Day())
}

// Clock 是“今天 09:30”。
func Clock(at string, now time.Time) string {
	d := At(at).Local()
	day, name := ToDay(d), ""
	switch day {
	case ToDay(now):
		name = "今天"
	case AddDays(ToDay(now), -1):
		name = "昨天"
	default:
		name = DayText(day, now)
	}
	return name + d.Format(" 15:04")
}

// Greet 照钟点打招呼。
func Greet(now time.Time) string {
	switch h := now.Local().Hour(); {
	case h < 5:
		return "夜深了"
	case h < 12:
		return "早上好"
	case h < 18:
		return "下午好"
	}
	return "晚上好"
}

func weekIndex(s string) int {
	if s == "天" {
		return 6
	}
	return strings.Index("一二三四五六日", s) / 3
}

const number = "[1-9]\\d?|[一二两三四五六七八九十]"

func countOf(s string) int {
	if s == "两" {
		return 2
	}
	if n, err := strconv.Atoi(s); err == nil {
		return n
	}
	return strings.Index("一二三四五六七八九十", s)/3 + 1
}

type span struct{ from, to string }

func num(s string) int { n, _ := strconv.Atoi(s); return n }
func on(y, m, d int) string {
	return time.Date(y, time.Month(m), d, 0, 0, 0, 0, time.Local).Format("2006-01-02")
}
func ymd(day string) (y, m int) { return num(day[:4]), num(day[5:7]) }

// days 认日子的几种说法。名字和前面、后面的字连着看，免得把“上周三的纪要”“每周一”“3 号楼”当成日子
var days = []struct {
	re   pattern
	read func(m *found, today string) *span
}{
	{re(`大后天|后天|明天|明早|明晚|今天|今晚`), func(m *found, today string) *span {
		n := 0
		switch {
		case m.text == "大后天":
			n = 3
		case m.text == "后天":
			n = 2
		case strings.HasPrefix(m.text, "明"):
			n = 1
		}
		day := AddDays(today, n)
		return &span{day, day}
	}},
	{re(`(?<![上每下大一两三四五六几个])(?:(这|本|下下|下)?个?(?:周|星期)([一二三四五六日天])(?:[、和到至](?:周|星期)?([一二三四五六日天])|(?:周|星期)([一二三四五六日天])|(?<=六)(日))?|(这|本|下下|下)(?:周|个?星期)(?![一二三四五六日天末]))`), func(m *found, today string) *span {
		monday := MondayOf(today)
		skip := func(s string) int {
			switch s {
			case "下下":
				return 14
			case "下":
				return 7
			}
			return 0
		}
		prefix, whole := m.g(1), m.g(6)
		if whole != "" {
			from := today
			if skip(whole) > 0 {
				from = AddDays(monday, skip(whole))
			}
			return &span{from, AddDays(monday, skip(whole)+6)}
		}
		base := AddDays(monday, skip(prefix))
		a := weekIndex(m.g(2))
		b := a
		if s := m.g(3) + m.g(4) + m.g(5); s != "" {
			b = weekIndex(s)
		}
		if prefix == "" && AddDays(base, max(a, b)) < today {
			base = AddDays(base, 7)
		}
		if b < a {
			return &span{AddDays(base, a), AddDays(base, b+7)}
		}
		return &span{AddDays(base, a), AddDays(base, b)}
	}},
	{re(`(?<![上每下几个])(这|本|下)?个?周末(?!愉快|好)`), func(m *found, today string) *span {
		n := 6
		if m.g(1) == "下" {
			n = 13
		}
		to := AddDays(MondayOf(today), n)
		return &span{max(AddDays(to, -1), today), to}
	}},
	{re(`(?<![\d.每])(?:(\d{4}) ?年 ?)?(1[0-2]|0?[1-9]) ?月 ?(3[01]|[12]\d|0?[1-9]) ?[日号](的)?`), func(m *found, today string) *span {
		year, mon, d, past := m.g(1), num(m.g(2)), num(m.g(3)), m.g(4) != ""
		y, _ := ymd(today)
		if year != "" {
			y = num(year)
		}
		day := on(y, mon, d)
		if num(day[8:]) != d {
			return nil
		}
		// “12 月 1 日的纪要”说的是过去；没写年份的“3 月 5 日”在年底说，是明年
		if day < today && (past || year != "" || DaysBetween(day, today) < 60) {
			return nil
		}
		if day < today {
			y, _ = ymd(today)
			day = on(y+1, mon, d)
		}
		return &span{day, day}
	}},
	{re(`(?<![\d.每第a-zA-Z月-])(?:(下)个?月 ?)?(3[01]|[12]\d|[1-9]) ?号(?![线楼店院门机房码字位桌厅馆库])(的)?`), func(m *found, today string) *span {
		y, mon := ymd(today)
		d, n := num(m.g(2)), 0
		if m.g(1) != "" {
			n = 1
		}
		day := on(y, mon+n, d)
		if day >= today {
			if num(day[8:]) != d {
				return nil
			}
			return &span{day, day}
		}
		if m.g(3) != "" {
			return nil
		}
		day = on(y, mon+1, d)
		return &span{day, day}
	}},
	{re(`(?<![每上])(下)?个?月底`), func(m *found, today string) *span {
		y, mon := ymd(today)
		if m.g(1) != "" {
			mon++
		}
		to := on(y, mon+1, 0)
		return &span{max(AddDays(to, -2), today), to}
	}},
	{re(`(?<![第\d.])(` + number + `) ?(天|周|个星期)(?:之|以)?(后|内)`), func(m *found, today string) *span {
		n := countOf(m.g(1))
		if m.g(2) != "天" {
			n *= 7
		}
		day := AddDays(today, n)
		if m.g(3) == "内" {
			return &span{today, day}
		}
		return &span{day, day}
	}},
}

var (
	dayTail = re(`^ ?(左右|之前|以前|前|内)`)
	dayLead = re(`^[\s，,、的]+`)
)

// ParseWhen 从一句话里认出时间：保留原话，另推算一个大概范围。有好几处时取最先说到的。没有就是 nil。
func ParseWhen(text string, now time.Time) (when *When, rest string) {
	today := ToDay(now)
	at, raw := -1, ""
	var best span
	for _, d := range days {
		m := d.re.find(text)
		if m == nil || (at >= 0 && m.at >= at) {
			continue
		}
		if r := d.read(m, today); r != nil {
			at, raw, best = m.at, strings.TrimSuffix(m.text, "的"), *r
		}
	}
	if at < 0 {
		return nil, ""
	}
	r := []rune(text)
	tail := dayTail.find(string(r[at+len([]rune(raw)):]))
	if tail != nil {
		raw += tail.text
	}
	if strings.HasSuffix(tail.g(1), "前") && best.from > today {
		best.from = today
	}
	rest = Trim(dayLead.cut(string(r[:at]) + string(r[at+len([]rune(raw)):])))
	return &When{Text: raw, From: best.from, To: best.to}, rest
}
