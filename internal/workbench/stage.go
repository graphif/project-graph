package workbench

import (
	"context"
	"time"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	e "github.com/graphif/project-graph/internal/editor"
	g "github.com/graphif/project-graph/internal/graph"
	r "github.com/graphif/project-graph/internal/render"
)

type Stage struct {
	Display, Temporary Display
	theme              *ui.Context
	View               *e.View
	Canvas             ui.Element
	Input              *ui.TextInputElement
	Text               *ui.Signal[string]
	Editing            *ui.Signal[bool]
	Error              func(error)
	Context            func(ui.Point, string)
	Focus              func()
	Update             func()
	Intercept          func(string, bool) bool
	drawing            painter
	Stats              r.Stats
	Draws              int
	Generated          int
	Direct             bool
	cache              sceneCache
	Grid               bool
}

func NewStage(v *e.View, report func(error)) *Stage {
	a := &Stage{View: v, Text: ui.NewSignal(""), Editing: ui.NewSignal(false), Error: report, Grid: true}
	a.drawing.stage = a
	return a
}
func (a *Stage) Refresh(err error) {
	if err != nil {
		a.Error(err)
	}
	if a.View.Editing != "" && !a.Editing.Peek() {
		a.Text.Set(a.View.Text())
		a.Editing.Set(true)
	}
	if a.View.Editing == "" && a.Editing.Peek() {
		a.Editing.Set(false)
	}
	a.Canvas.Repaint()
	if a.Update != nil {
		a.Update()
	}
}
func (a *Stage) Finish() error {
	if a.View.Editing == "" {
		return nil
	}
	err := a.View.CommitText(a.Text.Peek())
	if err == nil {
		a.Editing.Set(false)
		a.Canvas.Repaint()
	}
	return err
}
func (a *Stage) Show() {
	a.theme = ui.Current()
	ui.OnCleanup(func() { a.cache = sceneCache{}; a.theme = nil; a.drawing.images = nil; a.drawing.labels = nil })
	ui.Box().Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0), s.Overflow(s.Clip)).Children(func() {
		ui.Box().Ref(&a.Canvas).Focusable().Label("节点画布").Style(s.Width(s.Fill), s.Height(s.Fill)).OnPointer(a.pointer).OnPointerMove(func(x, y float32) { a.View.Cursor = g.Point{X: float64(x), Y: float64(y)} }).OnScroll(a.scroll).OnKey(func(k ui.KeyEvent) bool { return a.key(k, true) }).OnKeyUp(func(k ui.KeyEvent) bool { return a.key(k, false) }).OnFocus(func(focused bool) {
			if !focused {
				a.View.Cancel()
				a.Refresh(nil)
			}
		}).OnPinch(func(pn ui.Pinch) {
			v := a.View
			if v.Gesture != nil || v.Editing != "" || pn.Scale <= 0 {
				return
			}
			anchor := g.Point{X: float64(pn.X), Y: float64(pn.Y)}
			world := v.Camera.World(anchor)
			v.Camera.Set(v.Camera.Center, v.Camera.Zoom()*float64(pn.Scale))
			v.Camera.Center = v.Camera.Center.Add(world.Sub(v.Camera.World(anchor)))
			a.Canvas.Repaint()
		}).Draw(a.Draw)
		ui.Show(a.Editing, func() {
			v := a.View
			box := v.Scene.Bounds(v.Editing)
			p := v.Camera.Screen(g.Point{X: box[0], Y: box[1]})
			bounds := a.Canvas.Bounds()
			width := max(100, min(max(220, float32(box[2]*v.Camera.Zoom())+36), bounds.W-16))
			x := max(8, min(float32(p.X), bounds.W-width-8))
			y := max(8, min(float32(p.Y), bounds.H-58))
			a.Input = ui.TextInput(a.Text).OnSubmit(func() { a.Refresh(a.Finish()); a.Canvas.Focus() })
			a.Input.Label("编辑对象文字").Style(s.Position(s.Absolute), s.Left(x), s.Top(y), s.Width(width), s.FontSize(20), s.Padding(10, 12)).OnKey(func(ev ui.KeyEvent) bool {
				if ev.Key == ui.KeyEscape {
					a.View.Editing = ""
					a.Editing.Set(false)
					a.Canvas.Focus()
					a.Canvas.Repaint()
					return true
				}
				return false
			}).OnFocus(func(focus bool) {
				if !focus && a.Editing.Peek() {
					a.Refresh(a.Finish())
				}
			})
			a.Input.Focus()
			a.Input.SetTextSelection(0, utf8.RuneCountInString(a.Text.Peek()))
		})
	})
}
func (a *Stage) pointer(ev ui.PointerEvent) {
	p := g.Point{X: float64(ev.X), Y: float64(ev.Y)}
	v := a.View
	var err error
	switch ev.Kind {
	case ui.PointerPress:
		if a.Focus != nil {
			a.Focus()
		}
		if err = a.Finish(); err == nil {
			a.Canvas.Focus()
			err = v.Press(context.Background(), p, int(ev.Button), int(ev.Clicks), ev.Mods&(ui.Ctrl|ui.Shift|ui.Super) != 0)
		}
	case ui.PointerMove:
		v.Move(p)
		a.Canvas.Repaint()
		return
	case ui.PointerRelease:
		var menu bool
		menu, err = v.Release(context.Background(), p)
		if menu && a.Context != nil {
			router, _ := v.Catalog.Render.Routers.Get(v.Pipeline.Config.Router)
			hit, _ := v.Scene.Hit(v.Camera.World(p), 5/v.Camera.Zoom(), router)
			a.Context(ev.Window, hit)
		}
	case ui.PointerCancel:
		v.Cancel()
	}
	a.Refresh(err)
}
func (a *Stage) scroll(ev ui.ScrollEvent) bool {
	v := a.View
	if v.Editing != "" || v.Gesture != nil {
		return true
	}
	dx, dy := ev.Distance()
	if ev.Precise {
		v.Camera.Pan(g.Point{X: -float64(dx), Y: -float64(dy)})
	} else {
		// An idle canvas has no frame clock. Start the spring on the next paint.
		var now time.Time
		if v.Camera.Moving() {
			now = v.Last
		}
		v.Camera.Wheel(g.Point{X: float64(ev.X), Y: float64(ev.Y)}, -float64(dy)/40, now)
	}
	a.Canvas.Repaint()
	return true
}
func keyName(ev ui.KeyEvent) string {
	var key string
	switch {
	case ev.Key >= ui.KeyA && ev.Key <= ui.KeyZ:
		key = string('a' + rune(ev.Key-ui.KeyA))
	case ev.Key >= ui.Key0 && ev.Key <= ui.Key9:
		key = string('0' + rune(ev.Key-ui.Key0))
	}
	switch ev.Key {
	case ui.KeyBackspace:
		key = "backspace"
	case ui.KeyLeft:
		key = "left"
	case ui.KeyRight:
		key = "right"
	case ui.KeyUp:
		key = "up"
	case ui.KeyDown:
		key = "down"
	case ui.KeyTab:
		key = "tab"
	case ui.KeyEscape:
		key = "escape"
	case ui.KeyEnter:
		key = "enter"
	case ui.KeySpace:
		key = "space"
	case ui.KeyDelete:
		key = "delete"
	}
	// USB HID 0x35 is the physical backquote key, including the Chinese middle dot layout.
	if ev.Code == 0x35 {
		key = "backquote"
	}
	if ev.Mods&ui.Ctrl != 0 {
		key = "ctrl+" + key
	}
	if ev.Mods&ui.Shift != 0 {
		key = "shift+" + key
	}
	if ev.Mods&ui.Alt != 0 {
		key = "alt+" + key
	}
	if ev.Mods&ui.Super != 0 {
		key = "meta+" + key
	}
	return key
}
func (a *Stage) key(ev ui.KeyEvent, down bool) bool {
	if a.Editing.Peek() {
		return false
	}
	if ev.Repeat {
		return true
	}
	key := keyName(ev)
	if a.Intercept != nil && a.Intercept(key, down) {
		if !down {
			a.View.Keys.Up(key)
		}
		return true
	}
	v := a.View
	now := time.Now()
	a.Refresh(v.Key(context.Background(), key, down, now))
	keys := v.Keys
	if down && !keys.Last.IsZero() && keys.Last == now && keys.Timeout > 0 {
		ctx := a.theme
		ctx.After(keys.Timeout, func() {
			if a.theme != ctx || keys != v.Keys || keys.Last != now {
				return
			}
			in := v.Invocation("keyboard")
			actions := keys.Expire(now.Add(keys.Timeout), &v.Catalog.Commands, in)
			a.Refresh(v.Run(context.Background(), in, actions...))
		})
	}
	return true
}
func (a *Stage) Draw(p *ui.Painter, b ui.Rect) {
	v := a.View
	a.Draws++
	v.Camera.Size = g.Point{X: float64(b.W), Y: float64(b.H)}
	if v.Advance(p.Now()) {
		p.AnimationFrame()
	}
	p.Clip(b, 0, func() { a.render(p, b) })
}
