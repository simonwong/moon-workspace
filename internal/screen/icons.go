package screen

import (
	"embed"
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"moon-workspace/internal/domain"
)

// 图标来自 Lucide（ISC，https://lucide.dev）
//
//go:embed icons/*.svg
var lucide embed.FS

func icon(name string) *ui.SVG { return thin(name, 2) }

func thin(name string, width float32) *ui.SVG {
	b, err := lucide.ReadFile("icons/" + name + ".svg")
	if err != nil {
		panic(err)
	}
	return ui.MustParseSVG([]byte(strings.Replace(string(b), `stroke-width="2"`, fmt.Sprintf(`stroke-width="%g"`, width), 1)))
}

var (
	icBack     = icon("chevron-left")
	icSearch   = icon("search")
	icCheck    = icon("check")
	icRight    = icon("chevron-right")
	icDown     = icon("chevron-down")
	icInfo     = icon("info")
	icPlus     = icon("plus")
	icClose    = icon("x")
	icUpDown   = icon("chevrons-up-down")
	icOut      = icon("arrow-up-right")
	icPencil   = icon("pencil")
	icSend     = icon("arrow-up")
	icStop     = icon("square")
	icHalt     = mark(`<rect x="1.5" y="1.5" width="13" height="13" rx="2.5" fill="currentColor"/>`)
	icUndo     = icon("undo-2")
	icReturn   = icon("arrow-left")
	icMore     = icon("ellipsis")
	icMerge    = icon("merge")
	icTrash    = icon("trash-2")
	icFolder   = icon("folder-open")
	icKey      = icon("key-round")
	icTakeOut  = icon("folder-minus")
	icTop      = icon("arrow-up-to-line")
	icPutIn    = icon("folder-input")
	icWarn     = icon("triangle-alert")
	icDrop     = icon("circle-minus")
	icPause    = icon("circle-pause")
	icBook     = icon("book-open")
	icFinish   = icon("circle-stop")
	icHome     = thin("house", 1.75)
	icTasks    = thin("list-tree", 1.75)
	icAll      = thin("layout-grid", 1.75)
	icMindset  = thin("waypoints", 1.75)
	icEnded    = thin("archive", 1.75)
	icSpaces   = thin("layers", 1.75)
	icSettings = thin("settings", 1.75)
)

// 优先级和状态的小图形，样子照 Linear。只用深浅，不用颜色：蓝色留给最前面那件
func mark(inside string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16" width="16" height="16" fill="none">` + inside + `</svg>`))
}

// bars 是三根柱子，亮几根就是几档
func bars(lit int) *ui.SVG {
	out := ""
	for i, b := range []struct{ x, y, h float64 }{{2, 9, 5}, {6.5, 6, 8}, {11, 3, 11}} {
		dim := .3
		if i < lit {
			dim = 1
		}
		out += fmt.Sprintf(`<rect x="%g" y="%g" width="3" height="%g" rx="1" fill="currentColor" opacity="%g"/>`, b.x, b.y, b.h, dim)
	}
	return mark(out)
}

const ring = `<circle cx="8" cy="8" r="6" stroke="currentColor" stroke-width="1.5"/>`

// disc 是实心的圆，中间挖出一个记号
func disc(cut string) *ui.SVG {
	return mark(`<mask id="m"><rect width="16" height="16" fill="#fff"/><path d="` + cut + `" stroke="#000" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"/></mask><circle cx="8" cy="8" r="6.75" fill="currentColor" mask="url(#m)"/>`)
}

var (
	levelMarks = map[domain.Priority]*ui.SVG{
		"":            mark(`<rect x="2" y="7.25" width="3" height="1.5" rx=".75" fill="currentColor"/><rect x="6.5" y="7.25" width="3" height="1.5" rx=".75" fill="currentColor"/><rect x="11" y="7.25" width="3" height="1.5" rx=".75" fill="currentColor"/>`),
		domain.Urgent: mark(`<path fill-rule="evenodd" clip-rule="evenodd" fill="currentColor" d="M4 1h8a3 3 0 0 1 3 3v8a3 3 0 0 1-3 3H4a3 3 0 0 1-3-3V4a3 3 0 0 1 3-3Zm3 3v5h2V4H7Zm0 6.5v2h2v-2H7Z"/>`),
		domain.High:   bars(3),
		domain.Medium: bars(2),
		domain.Low:    bars(1),
	}
	dashedMark = mark(`<circle cx="8" cy="8" r="6" stroke="currentColor" stroke-width="1.5" stroke-dasharray="2 1.77"/>`)
	openMark   = mark(ring + `<path d="M8 4.5a3.5 3.5 0 0 1 0 7Z" fill="currentColor"/>`)
	waitMark   = mark(ring + `<path d="M8 5v3l2 1.5" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"/>`)
	doneMark   = disc("M5.25 8.25l2 2 3.5-4")
	noMark     = disc("M6 6l4 4M10 6l-4 4")

	taskMarks = map[domain.TaskState]*ui.SVG{
		domain.Candidate: dashedMark, domain.Proposed: dashedMark, domain.Open: openMark, domain.Waiting: waitMark,
		domain.Done: doneMark, domain.Declined: noMark, domain.GivenUp: noMark,
	}
	// 项目的状态借任务的图形：在做、等着、停着、完了
	projectMarks = map[domain.State]*ui.SVG{
		domain.Build: openMark, domain.Iterate: openMark, domain.Care: waitMark,
		domain.Paused: dashedMark, domain.Completed: doneMark, domain.Dropped: noMark,
	}
	kindMarks = map[domain.Kind]*ui.SVG{
		domain.App: thin("app-window", 1.75), domain.Site: thin("globe", 1.75), domain.Tool: thin("wrench", 1.75),
		domain.Ongoing: thin("repeat", 1.75), domain.Other: thin("shapes", 1.75),
	}
)

// pic 是一个图标，跟着字的颜色
func pic(svg *ui.SVG, size float32) ui.Element {
	return ui.Icon(svg).Style(s.Size(size), s.Shrink(0))
}

// kindMark 说是哪类项目。名字就写在旁边，读屏不用再念
func kindMark(k domain.Kind, size float32) ui.Element {
	return ui.Row().Style(s.Size(size), s.Shrink(0), s.Radius(radiusFull), s.Background(bgSelected), muted, s.Align(s.Center), s.Justify(s.Center)).
		Tooltip(domain.Kinds[k]).AccessHidden(true).
		Children(func() { pic(kindMarks[k], size*.56) })
}
