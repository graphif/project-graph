package workbench

import (
	"context"
	"strings"
	"time"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	e "github.com/graphif/project-graph/internal/editor"
	g "github.com/graphif/project-graph/internal/graph"
	r "github.com/graphif/project-graph/internal/render"
)

type Stage struct {
	Style              CanvasStyle
	Display, Temporary Display
	theme              *ui.Context
	View               *e.View
	Canvas             ui.Element
	Input              *ui.TextAreaElement
	Text               *ui.Signal[string]
	Editing            *ui.Signal[string]
	Error              func(error)
	Context            func(ui.Point, g.Point, string)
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

var enterKeys = []string{"enter", "shift+enter", "ctrl+enter", "alt+enter"}

func enterLabel(key string) string {
	switch key {
	case "shift+enter":
		return "Shift+Enter"
	case "ctrl+enter":
		if ui.Cmd == ui.Super {
			return "⌘+Enter"
		}
		return "Ctrl+Enter"
	case "alt+enter":
		return "Alt+Enter"
	}
	return "Enter"
}

func editKeys(b e.Behavior) (lineBreak, submit string) {
	lineBreak, submit = "shift+enter", "enter"
	if b.EnterNewline {
		lineBreak, submit = "enter", "ctrl+enter"
	}
	if b.LineBreakKey != "" {
		lineBreak = b.LineBreakKey
	}
	if b.SubmitKey != "" {
		submit = b.SubmitKey
	}
	return lineBreak, submit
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
	lineHeight := float32(1.5)
	padding := font * 14 / 32
	foreground := color(o.Properties.String("color"), s.Transparent)
	ink := contrast(foreground)
	initial := o.Bounds
	bg := s.Transparent
	var labelCenter g.Point
	if len(o.Ends) > 1 {
		router, _ := v.Catalog.Render.Routers.Get(v.Pipeline.Config.Router)
		path := v.Scene.Route(o, 1, router, r.Full, nil)
		if len(path) > 1 {
			labelCenter = labelPoint(path, o.Properties.Number("textPosition", .5))
		}
		width := o.Properties.Number("strokeWidth", 2)
		if source := v.Scene.Nodes.Get(o.Ends[0]); source != nil && o.Properties["strokeWidth"] == nil && v.Catalog.Types.Can(source.Object, e.WidthMode) {
			width = source.Object.Properties.Number("fontSize", 32) / 16
		}
		font = float32(16*width) * z
		lineHeight = 1.2
		padding = 4 * z
		ink = color(o.Properties.String("color"), s.Palette.TextMuted)
		bg = s.Palette.Background
	} else if v.Catalog.Types.Can(o, e.Container) {
		initial[3] = 60
		lineHeight = 1
	}
	style := textStyle(o.Properties.String("fontFamily"), int(o.Properties.Number("fontWeight", 400)), max(1, min(512, font)), lineHeight)
	labelBox := func(value string) g.Rect {
		layout := a.theme.ShapeText(value, style, 0)
		w, h := float64(max(font, layout.Width)+padding*2)/float64(z), float64(max(lineHeight*font, layout.Height)+padding*2)/float64(z)
		return g.Rect{labelCenter.X - w/2, labelCenter.Y - h/2, w, h}
	}
	if len(o.Ends) > 1 {
		initial = labelBox(a.Text.Peek())
	}
	box := ui.NewSignal(initial)
	ui.Watch(a.Text.Get, func(value, _ string) {
		if v.Editing != id || v.Catalog.Types.Can(o, e.Container) {
			return
		}
		if len(o.Ends) > 1 {
			box.Set(labelBox(value))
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
	lineBreak, submit := editKeys(v.Behavior)
	a.Input = ui.TextAreaBase(a.Text).OnTextKey(func(k ui.TextKey) bool {
		if a.Input.Composing() {
			return false
		}
		if k.Key == ui.KeyEscape {
			if v.ShouldCommitOnEscape() {
				finish()
				return true
			}
			v.Editing = ""
			v.Scene.Preview = nil
			a.Editing.Set("")
			a.Canvas.Focus()
			a.Refresh(nil)
			return true
		}
		if k.Key == ui.KeyTab && k.Mods == 0 {
			start, end := a.Input.TextSelection()
			if v.Behavior.TabIndent {
				a.Input.ReplaceText(start, end, "\t")
				return true
			}
			a.Refresh(v.ContinueText(context.Background(), a.Text.Peek(), max(start, end)))
			return true
		}
		if k.Key == ui.KeyEnter {
			mods := k.Mods
			if mods == ui.Cmd {
				mods = ui.Ctrl
			}
			switch keyName(ui.KeyEvent{Key: k.Key, Mods: mods}) {
			case submit:
				finish()
			case lineBreak:
				start, end := a.Input.TextSelection()
				a.Input.ReplaceText(start, end, "\n")
			}
			return true
		}
		return false
	})
	a.Input.Label("编辑对象文字").FocusRing(false).Style(s.Position(s.Absolute), s.MinWidth(0), s.MinHeight(0), s.Background(bg), style, s.Dynamic(func() s.Attr {
		textColor := ink
		if foreground.A != 255 && len(o.Ends) < 2 {
			textColor = contrast(a.theme.Theme().Resolve(s.Palette.Background))
		}
		r := box.Get()
		at := v.Camera.Screen(g.Point{X: r[0], Y: r[1]})
		width, height := float32(r[2])*z, float32(r[3])*z
		width = max(width, 2*padding+font)
		return s.Of(s.TextColor(textColor), s.Left(float32(at.X)), s.Top(float32(at.Y)), s.Width(width+2), s.Height(height+1), s.Padding(padding))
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
			a.Context(ev.Window, p, hit)
		}
	case ui.PointerCancel:
		v.Cancel()
	}
	a.Refresh(err)
}

type WheelRule struct {
	Mode    string `json:"mode,omitempty"`
	Reverse bool   `json:"reverse,omitempty"`
}

func (style CanvasStyle) wheel(i int) WheelRule {
	rule := style.Wheels[i]
	if rule.Mode == "" {
		rule.Mode = [...]string{"zoom", "moveX", "none", "none"}[i]
	}
	return rule
}
func (a *Stage) scroll(ev ui.ScrollEvent) bool {
	v := a.View
	if v.Editing != "" {
		if v.Behavior.KeepEditingOnWheel {
			return true
		}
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
	index := 0
	switch {
	case ev.Mods&ui.Shift != 0:
		index = 1
	case ev.Mods&(ui.Ctrl|ui.Super) != 0:
		index = 2
	case ev.Mods&ui.Alt != 0:
		index = 3
	}
	rule := a.Style.wheel(index)
	if ev.Precise && index == 0 {
		rule = WheelRule{Mode: "move"}
	}
	if rule.Reverse {
		dx, dy = -dx, -dy
	}
	switch rule.Mode {
	case "move":
		v.Camera.Pan(g.Point{X: -float64(dx), Y: -float64(dy)})
	case "moveX":
		v.Camera.Pan(g.Point{X: -float64(dx + dy)})
	case "zoom":
		// An idle canvas has no frame clock. Start the spring on the next paint.
		var now time.Time
		if v.Camera.Moving() {
			now = v.Last
		}
		center := g.Point{X: float64(ev.X), Y: float64(ev.Y)}
		if a.Style.CenterZoom {
			center = v.Camera.Size.Mul(.5)
		}
		v.Camera.Wheel(center, -float64(dy)/40, now)
	default:
		return true
	}
	a.Canvas.Repaint()
	return true
}
func keyName(ev ui.KeyEvent) string {
	// On the Chinese layout the physical backquote key can type a middle dot.
	if ev.Code == ui.CodeBackquote {
		ev.Key = ui.KeyBackquote
	}
	shortcut := ui.KeyShortcut{Key: ev.Key, Mods: ev.Mods}
	if name := shortcut.Accelerator(); name != "" {
		return strings.ToLower(name)
	}
	// These keys are available to the canvas but not to system menus.
	name := map[ui.Key]string{ui.KeyBackquote: "backquote", ui.KeyInsert: "insert", ui.KeySemicolon: ";", ui.KeyQuote: "'", ui.KeyBracketLeft: "[", ui.KeyBracketRight: "]", ui.KeyBackslash: "\\", ui.KeyBack: "back", ui.KeyForward: "forward"}[ev.Key]
	if name == "" {
		return ""
	}
	shortcut.Key = ui.KeyA
	return strings.ToLower(strings.TrimSuffix(shortcut.Accelerator(), "A")) + name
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
	if down && a.Context != nil && v.Gesture == nil && (ev.Key == ui.KeyContextMenu && ev.Mods == 0 || ev.Key == ui.KeyF10 && ev.Mods == ui.Shift) {
		at := v.Camera.Size.Mul(.5)
		hit := ""
		if selected := v.Selected(); len(selected) > 0 {
			hit = selected[0]
			if object := v.Scene.Get(hit); object != nil {
				at = v.Camera.Screen(object.Bounds.Center())
			}
		}
		b := a.Canvas.Bounds()
		a.Context(ui.Point{X: b.X + min(b.W, max(0, float32(at.X))), Y: b.Y + min(b.H, max(0, float32(at.Y)))}, at, hit)
		return true
	}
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
	v.Scene.SummaryLimit = 0
	if z := v.Camera.Zoom(); a.Style.GroupTitles != "none" && z <= fallback(a.Style.GroupZoom, .45) {
		v.Scene.SummaryLimit = max(v.Camera.Size.X, v.Camera.Size.Y) * fallback(a.Style.GroupRatio, .15) / z
	}
	v.Scene.HideContents = a.Style.HideGroupContents
	p.Clip(b, 0, func() { a.render(p, b) })
}
