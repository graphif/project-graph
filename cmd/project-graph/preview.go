package main

import (
	"fmt"
	"math"
	"time"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type preview struct {
	canvas               ui.Element
	field                *ui.TextInputElement
	name                 *ui.Signal[string]
	mode                 *ui.Signal[int]
	selected             int
	labels               [7]label
	positions            [7]ui.Point
	zoom                 camera
	dragging             bool
	grab, original       ui.Point
	path                 ui.Path
	points               [][2]float32
	size, scope          *ui.Signal[int]
	paused               *ui.Signal[bool]
	status               *ui.Signal[string]
	graph                *stressGraph
	lastFrame, lastCount time.Time
	seconds              float64
	frames               int
}

func newPreview() *preview {
	v := &preview{
		mode: ui.NewSignal(0), size: ui.NewSignal(0), scope: ui.NewSignal(0),
		paused: ui.NewSignal(false), status: ui.NewSignal(""),
		points: make([][2]float32, 0, 6*14),
	}
	for i, text := range [...]string{"项目规划", "调研", "产品设计", "开发", "访谈记录", "原型 Prototype", "验收测试"} {
		v.labels[i].text = text
	}
	v.name = ui.NewSignal(v.labels[0].text)
	v.reset()
	return v
}

func (v *preview) reset() {
	v.positions = [...]ui.Point{{X: -345}, {X: -40, Y: -150}, {X: -40}, {X: -40, Y: 150}, {X: 275, Y: -195}, {X: 275, Y: -60}, {X: 275, Y: 135}}
	v.zoom = camera{}
	v.canvas.Repaint()
}

func (v *preview) view() {
	editing := func() bool { return v.size.Get() == 0 }
	stressMode := func() bool { return v.size.Get() > 0 }
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		ui.Row().Style(s.Padding(10, 18), s.Gap(12)).Children(func() {
			ui.Text("节点数量").Style(s.FontWeight(s.Medium))
			ui.Segmented(v.size, "示例", "100", "1 千", "1 万", "10 万", "100 万").Label("节点规模")
			ui.Show(stressMode, func() {
				ui.Spacer()
				ui.Segmented(v.scope, "全图", "局部").Label("可见区域")
				ui.Button(func() string {
					if v.paused.Get() {
						return "继续"
					}
					return "暂停"
				}).OnClick(func() { v.paused.Set(!v.paused.Peek()) })
			})
		})
		ui.Show(editing, func() {
			ui.Row().Style(s.Padding(12, 18), s.Gap(12), s.Background(s.Palette.Surface)).Children(func() {
				ui.Text("节点文字").Style(s.FontWeight(s.Medium))
				v.field = ui.TextInput(v.name).OnSubmit(v.commitText)
				v.field.OnFocus(func(focused bool) {
					if !focused {
						v.commitText()
					}
				})
				v.field.Label("节点文字输入框").Placeholder("输入文字").Style(s.Grow(1), s.MinWidth(80), s.MaxWidth(340))
				ui.Spacer()
				ui.Segmented(v.mode, "贝塞尔曲线", "批量折线").Label("连线绘制方式")
				ui.Button("复位").OnClick(v.reset)
			})
		})
		ui.Divider()
		ui.Box().Ref(&v.canvas).Label("节点画布").Style(s.Grow(1), s.Overflow(s.Clip)).
			OnPointer(v.pointer).OnScroll(v.scroll).Draw(v.draw)
		ui.Divider()
		ui.Row().Style(s.Gap(16), s.Padding(8, 18), s.FontSize(12), s.TextColor(s.Palette.TextMuted)).Children(func() {
			ui.Show(editing, func() {
				ui.Text("双击编辑 · Enter 确认 · 拖动节点 · 滚轮缩放")
				ui.Spacer()
				ui.Text(func() string { return fmt.Sprintf("%d 字符", utf8.RuneCountInString(v.name.Get())) })
			})
			ui.Show(stressMode, func() { ui.Text(v.status) })
		})
	})
	ui.Watch(v.size.Get, func(size, _ int) {
		v.dragging = false
		v.graph = nil
		if size > 0 {
			v.graph = makeStressGraph(sizes[size-1])
		}
	})
	ui.Effect(func() {
		v.mode.Get()
		v.size.Get()
		v.scope.Get()
		v.paused.Get()
		v.lastFrame = time.Time{}
		v.lastCount = time.Time{}
		v.frames = 0
		v.canvas.Repaint()
	})
	ui.AfterFrame(v.updateStatus)
}

func (v *preview) updateStatus() {
	if v.graph == nil || v.lastFrame.IsZero() {
		return
	}
	if v.lastFrame == v.lastCount {
		return
	}
	elapsed := v.lastFrame.Sub(v.lastCount)
	rate := "采样中"
	if v.paused.Peek() {
		rate = "已暂停"
	} else if !v.lastCount.IsZero() {
		v.frames++
		if elapsed < 500*time.Millisecond {
			return
		}
		rate = fmt.Sprintf("%.1f 帧/秒", float64(v.frames)/elapsed.Seconds())
	}
	v.lastCount, v.frames = v.lastFrame, 0
	n := len(v.graph.items)
	v.status.Set(fmt.Sprintf("节点 %d / %d    连线 %d / %d    %s", v.graph.visibleNodes, n, v.graph.visibleEdges, 2*n, rate))
}

func (v *preview) commitText() {
	l := &v.labels[v.selected]
	if text := v.name.Peek(); text != "" && text != l.text {
		l.text = text
		l.layout = nil
		v.canvas.Repaint()
	}
	v.name.Set(l.text)
}

func (v *preview) pointer(e ui.PointerEvent) {
	if v.graph != nil {
		return
	}
	switch e.Kind {
	case ui.PointerPress:
		if e.Button != 0 {
			return
		}
		for i := len(v.labels) - 1; i >= 0; i-- {
			b := v.labels[i].box
			if e.Window.X < b.X || e.Window.X > b.X+b.W || e.Window.Y < b.Y || e.Window.Y > b.Y+b.H {
				continue
			}
			v.commitText()
			v.selected = i
			v.zoom.stop()
			v.name.Set(v.labels[i].text)
			if e.Clicks == 2 {
				v.field.Focus()
				v.field.SetTextSelection(0, utf8.RuneCountInString(v.name.Peek()))
			} else {
				v.grab, v.original, v.dragging = e.Window, v.positions[i], true
			}
			v.canvas.Repaint()
			return
		}
	case ui.PointerMove:
		if v.dragging {
			z := v.scale(v.canvas.Bounds())
			v.positions[v.selected] = ui.Point{X: v.original.X + (e.Window.X-v.grab.X)/z, Y: v.original.Y + (e.Window.Y-v.grab.Y)/z}
			v.canvas.Repaint()
		}
	case ui.PointerCancel, ui.PointerRelease:
		if v.dragging && e.Kind == ui.PointerCancel {
			v.positions[v.selected] = v.original
			v.canvas.Repaint()
		}
		v.dragging = false
	}
}

func (v *preview) scale(r ui.Rect) float32 {
	return min(r.W/1340, r.H/860) * float32(math.Exp(v.zoom.value))
}

func (v *preview) draw(p *ui.Painter, r ui.Rect) {
	p.Clip(r, 0, func() { v.drawCanvas(p, r) })
}

func (v *preview) drawCanvas(p *ui.Painter, r ui.Rect) {
	if v.graph != nil {
		if !v.paused.Peek() {
			if !v.lastFrame.IsZero() {
				v.seconds += p.Now().Sub(v.lastFrame).Seconds()
			}
			p.AnimationFrame()
		}
		v.lastFrame = p.Now()
		v.graph.draw(p, r, v.scope.Peek() == 1, v.seconds)
		return
	}
	if v.zoom.advance(p.Now(), p.ReduceMotion()) {
		p.AnimationFrame()
	}
	z := v.scale(r)
	x := r.X + r.W/2 + float32(v.zoom.x)
	y := r.Y + r.H/2 + float32(v.zoom.y)
	p.Fill(r, s.Palette.Background, 0)
	for i, pos := range v.positions {
		v.labels[i].place(p, v.labels[i].text, x+pos.X*z, y+pos.Y*z, z)
	}
	v.points = v.points[:0]
	for i, parent := range [...]int{0, 0, 0, 1, 2, 3} {
		a, b := v.labels[parent].box, v.labels[i+1].box
		c := curve{a.X + a.W, a.Y + a.H/2, b.X, b.Y + b.H/2}
		if a.X+a.W/2 > b.X+b.W/2 {
			c.x0, c.x1 = a.X, b.X+b.W
		}
		if v.mode.Peek() == 0 {
			v.path.Reset()
			c.path(&v.path)
			p.StrokePath(&v.path, 2*z, s.Palette.TextMuted)
		} else {
			v.points = c.appendTo(v.points)
		}
	}
	if len(v.points) > 0 {
		p.StrokePolyline(v.points, 2*z, s.Palette.TextMuted)
	}
	for i, l := range v.labels {
		border, fill := s.Palette.TextMuted, s.Palette.Surface
		if i == v.selected {
			border, fill = s.Palette.Accent, s.Palette.Selection
		}
		l.paint(p, z, fill, border, s.Palette.Text)
	}
}
