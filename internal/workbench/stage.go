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
	Input              *ui.TextAreaElement
	Text               *ui.Signal[string]
	Editing            *ui.Signal[string]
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
	a := &Stage{View: v, Text: ui.NewSignal(""), Editing: ui.NewSignal(""), Error: report, Grid: true}
	a.drawing.stage = a
	return a
}
func (a *Stage) Refresh(err error) {
	if err != nil {
		a.Error(err)
	}
	if id := a.View.Editing; id != a.Editing.Peek() {
		a.Text.Set(a.View.Text())
		a.Editing.Set(id)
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
		a.Editing.Set("")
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
		ui.DynamicOn(a.Editing.Get, func(id string) {
			if id != "" {
				a.editText()
			}
		})
	})
}

func (a *Stage) editText() {
	v := a.View
	id := v.Editing
	item := v.Scene.Get(id)
	if item == nil {
		return
	}
	o := item.Object
	z := float32(v.Camera.Zoom())
	font := float32(o.Properties.Number("fontSize", 32)) * z
	initial := o.Bounds
	bg := s.Transparent
	if len(o.Ends) > 1 {
		router, _ := v.Catalog.Render.Routers.Get(v.Pipeline.Config.Router)
		path := v.Scene.Route(o, 1, router, r.Full, nil)
		if len(path) > 1 {
			pos := labelPoint(path, o.Properties.Number("textPosition", .5))
			initial = g.Rect{pos.X - 100, pos.Y - 22, 200, 44}
		}
		font = 18 * z
		bg = s.Palette.Background
	} else if v.Catalog.Types.Can(o, e.Container) {
		initial[3] = 48
		font = 24 * z
	}
	box := ui.NewSignal(initial)
	ui.Watch(a.Text.Get, func(value, _ string) {
		if v.Editing != id || len(o.Ends) > 1 || v.Catalog.Types.Can(o, e.Container) {
			return
		}
		box.Set(v.PreviewText(value))
		a.Canvas.Repaint()
	})
	finish := func() {
		err := a.Finish()
		a.Refresh(err)
		if err == nil {
			a.Canvas.Focus()
		}
	}
	a.Input = ui.TextArea(a.Text).OnTextKey(func(k ui.TextKey) bool {
		if a.Input.Composing() {
			return false
		}
		if k.Key == ui.KeyEscape {
			v.Editing = ""
			v.Scene.Preview = nil
			a.Editing.Set("")
			a.Canvas.Focus()
			a.Refresh(nil)
			return true
		}
		if k.Key == ui.KeyTab && k.Mods == 0 {
			start, end := a.Input.TextSelection()
			a.Refresh(v.ContinueText(context.Background(), a.Text.Peek(), max(start, end)))
			return true
		}
		if k.Key == ui.KeyEnter && k.Mods == 0 {
			finish()
			return true
		}
		return false
	})
	a.Input.Label("编辑对象文字").FocusRing(false).Style(s.Position(s.Absolute), s.MinWidth(0), s.MinHeight(0), s.BorderWidth(0), s.Radius(0), s.Background(bg), s.Focused(s.BorderWidth(0), s.Background(bg)), s.FontSize(max(1, min(512, font))), s.LineHeight(1.35), s.Dynamic(func() s.Attr {
		r := box.Get()
		at := v.Camera.Screen(g.Point{X: r[0], Y: r[1]})
		width, height := float32(r[2])*z, float32(r[3])*z
		padding := min(14*z, max(0, (height-1.35*font)/2))
		return s.Of(s.Left(float32(at.X)), s.Top(float32(at.Y)), s.Width(width), s.Height(height), s.Padding(padding, 12*z))
	})).OnFocus(func(focus bool) {
		if !focus && a.Editing.Peek() == id && v.Editing == id {
			a.Refresh(a.Finish())
		}
	})
	a.Input.Focus()
	end := utf8.RuneCountInString(a.Text.Peek())
	start := 0
	if v.EditAtEnd {
		start = end
	}
	a.Input.SetTextSelection(start, end)
}
func (a *Stage) pointer(ev ui.PointerEvent) {
	p := g.Point{X: float64(ev.X), Y: float64(ev.Y)}
	v := a.View
	var err error
	if v.Gesture != nil && (ev.Kind == ui.PointerMove || ev.Kind == ui.PointerRelease) {
		v.Gesture.Mod = ev.Mods&(ui.Ctrl|ui.Super) != 0
		v.Gesture.Shift = ev.Mods&ui.Shift != 0
	}
	switch ev.Kind {
	case ui.PointerPress:
		if a.Focus != nil {
			a.Focus()
		}
		if err = a.Finish(); err == nil {
			a.Canvas.Focus()
			err = v.PressModified(context.Background(), p, int(ev.Button), int(ev.Clicks), ev.Mods&(ui.Ctrl|ui.Super) != 0, ev.Mods&ui.Shift != 0)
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
	if v.Editing != "" {
		if err := a.Finish(); err != nil {
			a.Error(err)
			return true
		}
		a.Canvas.Focus()
	}
	if v.Gesture != nil {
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
	if a.Editing.Peek() != "" {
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
