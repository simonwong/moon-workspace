package screen

import (
	"math"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// 像素画的颗粒，全应用只有这两种，都在这里定：
//   - pitch、dot 是靠疏密说明暗的：右上角的月亮、项目页的小圆、设置页的图标、黑洞。点要看得见，不能再细。
//   - finePitch、fineDot 是一格一格画出来的小东西：小月亮、小猫、小鱼。都不大，细一档才画得出表情。
//
// 格子只用整数：普通屏一格是一个像素、视网膜屏是两个，别的数落在普通屏上会有的宽有的窄。
// 点的大小由 square 对齐到像素：2.4 在视网膜屏上是 2.5，在普通屏上是 2；1.5 在普通屏上是 2，正好没有缝。
const (
	pitch, dot         = 3.0, 2.4
	finePitch, fineDot = 2.0, 1.5
)

// snap 对齐到实际像素
func snap(p *ui.Painter, v float64) float64 {
	k := float64(p.Scale())
	return math.Round(v*k) / k
}

// square 填一个对齐到实际像素的小方块，动着的点也是利落的
func square(p *ui.Painter, x, y, size float64, c s.Color) {
	if d := float32(snap(p, size)); d > 0 {
		p.Fill(ui.Rect{X: float32(snap(p, x)), Y: float32(snap(p, y)), W: d, H: d}, c, 0)
	}
}
