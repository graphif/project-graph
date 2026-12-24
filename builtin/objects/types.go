package objects

import (
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"unicode"

	e "github.com/graphif/project-graph/internal/editor"
	g "github.com/graphif/project-graph/internal/graph"
	p "github.com/graphif/project-graph/internal/platform"
	r "github.com/graphif/project-graph/internal/render"
)

const (
	Text     g.ID = "prg:node.text"
	Point    g.ID = "prg:node.point"
	Section  g.ID = "prg:section"
	Ink      g.ID = "prg:drawing.pen"
	Line     g.ID = "prg:edge.line"
	Arc      g.ID = "prg:edge.arc"
	Spline   g.ID = "prg:edge.catmull-rom"
	Multiple g.ID = "prg:edge.multi-target"
	Image    g.ID = "prg:node.image"
	SVG      g.ID = "prg:node.svg"
	Media    g.ID = "prg:node.media"
)

func fixed(w, h float64) func(g.Object) g.Rect {
	return func(o g.Object) g.Rect {
		if o.Bounds[2] > 1 && o.Bounds[3] > 1 {
			return o.Bounds
		}
		return g.Rect{o.Bounds[0], o.Bounds[1], w, h}
	}
}

// TextMetrics is supplied by the native front end. Headless callers use
// deterministic estimates when no platform shaper is available.
type TextMetrics func(text, family string, weight int, size, wrap float64) (float64, int)

func estimateText(text, _ string, _ int, font, wrap float64) (float64, int) {
	longest, lines := 0., 0
	for _, line := range strings.Split(text, "\n") {
		size := 0.
		for _, r := range line {
			switch {
			case unicode.Is(unicode.Mn, r):
				continue
			case r == '\t':
				size += 2 * font
			case r < 128:
				size += .57 * font
			default:
				size += font
			}
		}
		longest = max(longest, size)
		if wrap > 0 {
			lines += max(1, int(math.Ceil(size/wrap)))
		} else {
			lines++
		}
	}
	return longest, lines
}

func measureText(o g.Object, metrics TextMetrics) g.Rect {
	font := max(6, min(512, o.Properties.Number("fontSize", 32)))
	padding := font * 14 / 32
	width := o.Properties.Number("width", 0)
	wrap := 0.
	if width > 0 {
		width = max(75, 2*padding+font, width)
		wrap = width - 2*padding
	}
	text := o.Properties.String("text")
	longest, lines := 0., 1
	if text != "" {
		longest, lines = metrics(text, o.Properties.String("fontFamily"), int(o.Properties.Number("fontWeight", 400)), font, wrap)
	}
	if width <= 0 {
		width = longest + 2*padding
	}
	return g.Rect{o.Bounds[0], o.Bounds[1], width, float64(max(1, lines))*font*1.5 + 2*padding}
}
func port(o g.Object, at g.Point, out bool) (g.Point, bool) {
	c := o.Bounds.Center()
	delta := at.Sub(c)
	ratio := max(math.Abs(delta.X)/max(1, o.Bounds[2]/2), math.Abs(delta.Y)/max(1, o.Bounds[3]/2))
	if ratio == 0 {
		return c, true
	}
	return c.Add(delta.Mul(1 / ratio)), true
}
func props(fields map[string]string) g.Props {
	out := g.Props{}
	for k, v := range fields {
		out.Set(k, v)
	}
	return out
}
func types(metrics TextMetrics) []g.Type {
	measure := func(o g.Object) g.Rect { return measureText(o, metrics) }
	defs := []g.Type{
		{ID: "prg:object", Version: 1, Caps: map[g.ID]bool{e.Selectable: true, e.Styleable: true, "prg:cuttable": true, "prg:lockable": true, "prg:exportable": true}, Schema: map[string]string{"color": "string", "details": "string", "locked": "boolean", "tags": "array"}, Allows: func(o g.Object, cap g.ID) bool {
			if cap == r.Summarizable {
				border := o.Properties.String("borderStyle")
				return !o.Properties.Flag("collapsed") && border != "none" && border != "dashed"
			}
			if cap == e.Resizable && o.Properties.Flag("collapsed") {
				return false
			}
			return cap == e.Selectable || cap == "prg:lockable" || !o.Properties.Flag("locked")
		}},
		{ID: "prg:entity", Parent: "prg:object", Version: 1, Caps: map[g.ID]bool{e.Movable: true, e.Containable: true, e.Resizable: true}},
		{ID: "prg:node", Parent: "prg:entity", Version: 1, Caps: map[g.ID]bool{e.Connectable: true, e.Editable: true}, TextKey: "text", Schema: map[string]string{"text": "string", "stroke": "string", "borderStyle": "string"}, Port: port, Measure: fixed(240, 140), Renderer: "prg:render.node"},
		{ID: Text, Parent: "prg:node", Version: 1, Title: "文本节点", Caps: map[g.ID]bool{e.WidthMode: true}, Schema: map[string]string{"width": "number", "fontSize": "number", "fontFamily": "string", "fontWeight": "number"}, Defaults: g.Props{"fontSize": json.RawMessage("32")}, Measure: measure, Resize: func(o g.Object, r g.Rect) (g.Rect, error) {
			if err := o.Properties.Put("width", max(75, r[2])); err != nil {
				return r, err
			}
			o.Bounds = r
			return measure(o), nil
		}},
		{ID: Point, Parent: "prg:node", Version: 1, Title: "连接点", Caps: map[g.ID]bool{e.Editable: false, e.Resizable: false}, Measure: fixed(30, 30),
			Port: func(o g.Object, _ g.Point, _ bool) (g.Point, bool) { return o.Bounds.Center(), true },
			Hit:  func(o g.Object, p g.Point) bool { return o.Bounds.Center().Sub(p).Length() <= o.Bounds[2]/2 }},
		{ID: Section, Parent: "prg:node", Version: 1, Title: "分组", Caps: map[g.ID]bool{e.Container: true, "prg:collapsible": true, r.Summarizable: true}, Defaults: props(map[string]string{"text": "分组"}), Measure: fixed(520, 360), Interior: func(o g.Object, p g.Point) bool {
			return !o.Properties.Flag("collapsed") && p.Y > o.Bounds[1]+60 && o.Bounds.Expand(-5).Contains(p)
		}},
		{ID: Ink, Parent: "prg:entity", Version: 1, Title: "画笔", Renderer: "prg:render.node", Hit: hitInk, Resize: resizeInk, Schema: map[string]string{"points": "array", "strokeWidth": "number"}},
		{ID: "prg:association", Parent: "prg:object", Version: 1, Caps: map[g.ID]bool{e.Editable: true}, TextKey: "text", Renderer: "prg:render.edge", Directions: edgeDirections, PrepareRoute: prepareRoute, Envelope: edgeEnvelope,
			Schema: map[string]string{"text": "string", "route": "string", "arrow": "string", "arrowType": "string", "strokeWidth": "number", "endpoint": "string", "sourcePort": "string", "targetPort": "string", "offset": "number", "tension": "number", "alpha": "number", "controls": "array", "textPosition": "number", "lineType": "string"}, Defaults: props(map[string]string{"route": "curve", "arrow": "end"}), Check: func(o g.Object) error {
				if len(o.Ends) < 2 {
					return fmt.Errorf("连线缺少端点")
				}
				for _, key := range []string{"sourceAnchor", "targetAnchor"} {
					if o.Properties[key] != nil {
						if _, ok := relativeAnchor(o.Properties, key); !ok {
							return fmt.Errorf("端点相对位置无效")
						}
					}
				}
				if raw := o.Properties["controls"]; raw != nil {
					var points []g.Point
					if json.Unmarshal(raw, &points) != nil || len(points) > 256 {
						return fmt.Errorf("样条控制点无效")
					}
				}
				return nil
			}},
		{ID: Line, Parent: "prg:association", Title: "普通连线", Version: 1, Caps: map[g.ID]bool{e.Adjustable: true, e.Reconnectable: true, lineStyle: true}},
		{ID: Arc, Parent: "prg:association", Title: "圆弧连线", Version: 1, Caps: map[g.ID]bool{e.Reconnectable: true, lineStyle: true}, Defaults: props(map[string]string{"route": "arc"})},
		{ID: Spline, Parent: "prg:association", Title: "样条连线", Version: 1, Caps: map[g.ID]bool{e.Reconnectable: true}, Defaults: props(map[string]string{"route": "spline"})},
		{ID: Multiple, Parent: "prg:association", Title: "多目标无向边", Version: 1, Caps: map[g.ID]bool{lineStyle: true}, Defaults: props(map[string]string{"arrow": "none", "route": "line"})},
		{ID: "prg:edge.sync", Parent: "prg:association", Title: "同步关系", Version: 1, Caps: map[g.ID]bool{"prg:cuttable": false}, Defaults: props(map[string]string{"route": "line", "arrow": "none"})},
	}
	for _, kind := range []struct {
		id         g.ID
		title, key string
	}{{"prg:node.image", "图片", "asset"}, {"prg:node.media", "媒体", "asset"}, {"prg:node.svg", "SVG", "asset"}, {"prg:node.url", "网址", "url"}, {"prg:node.latex", "LaTeX", "formula"}, {"prg:node.reference", "引用块", "reference"}, {"prg:node.extension", "扩展实体", "text"}} {
		def := g.Type{ID: kind.id, Parent: "prg:node", Title: kind.title, Version: 1, TextKey: kind.key, Schema: map[string]string{kind.key: "string"}, Defaults: props(map[string]string{"text": kind.title})}
		switch kind.id {
		case Media, "prg:node.url", "prg:node.reference", Image, SVG:
			def.Caps = map[g.ID]bool{"prg:openable": true}
		}
		if kind.key == "asset" {
			def.TextKey = "text"
			def.Resize = func(o g.Object, box g.Rect) (g.Rect, error) {
				if o.Bounds[2] > 0 {
					box[3] = max(1, box[2]*o.Bounds[3]/o.Bounds[2])
				}
				return box, nil
			}
		}
		defs = append(defs, def)
	}
	return defs
}
func Register(c *e.Catalog) (p.Release, error) {
	return RegisterWithText(c, estimateText)
}
func RegisterWithText(c *e.Catalog, metrics TextMetrics) (p.Release, error) {
	var group p.Group
	defs := types(metrics)
	if c.Types == nil {
		c.Types = new(g.Types)
	}
	if _, registered := c.Types.Resolve("prg:object"); !registered {
		stop, err := c.Types.Register("prg", defs...)
		if err != nil {
			return nil, err
		}
		group.Add(stop)
	}
	for _, def := range defs {
		if def.Title == "" || def.ID == Ink {
			continue
		}
		name := strings.TrimPrefix(string(def.ID), "prg:")
		name = strings.TrimPrefix(name, "node.")
		name = strings.TrimPrefix(name, "edge.")
		if def.ID == Spline {
			name = "spline"
		}
		preset := e.Preset{Type: def.ID, Title: def.Title, Relation: def.Parent == "prg:association"}
		if preset.Relation {
			preset.Icon = "link"
			preset.Settings = []string{"lineType", "arrow", "arrowType", "color"}
			if def.ID == Line {
				preset.Settings = append(preset.Settings, "route")
			}
		}
		if def.Caps[e.Reconnectable] {
			preset.Trace = traceAnchors
		}
		switch def.ID {
		case Text:
			preset.Icon = "text"
			preset.Settings = []string{"fontSize", "fontWeight", "fontFamily", "borderStyle", "color", "stroke"}
		case Section:
			preset.Icon = "group"
			preset.Settings = []string{"borderStyle", "color", "stroke"}
		case Image:
			preset.Extensions = []string{"png", "jpeg", "jpg", "webp", "bmp", "gif"}
			preset.Image = true
		case SVG:
			preset.Extensions = []string{"svg"}
			preset.Image = true
		case Media:
			preset.Extensions = []string{"mp3", "wav", "ogg", "m4a", "mp4", "webm", "mov"}
		}
		if len(preset.Extensions) > 0 {
			preset.AssetKey = "asset"
		}
		preset.Edit = def.ID != Point && !preset.Relation && preset.AssetKey == ""
		release, err := c.Presets.Register("prg", g.ID("prg:create."+name), preset)
		if err != nil {
			group.Close()
			return nil, err
		}
		group.Add(release)
	}
	for _, rule := range []struct{ name, gesture, held, preset, target string }{
		{"create-text", "primary.double.empty", "", "text", ""},
		{"create-point", "primary.double.empty", "backquote", "point", ""},
		{"connect-line", "secondary.drag.target", "", "line", ""},
		{"connect-spline", "secondary.drag.target", "c", "spline", ""},
		{"connect-new-text", "secondary.drag.empty", "", "line", "text"},
		{"connect-arc", "secondary.click.target", "", "arc", ""},
		{"create-child", "text.tab", "", "line", "text"},
	} {
		cmd := g.ID("prg:object.create")
		if strings.HasPrefix(rule.gesture, "secondary") {
			cmd = "prg:relation.create"
		}
		if rule.gesture == "text.tab" {
			cmd = "prg:tree.branch"
		}
		a := p.Action{Command: cmd, Args: p.Args{"preset": "prg:create." + rule.preset}}
		if rule.target != "" {
			a.Args["targetPreset"] = "prg:create." + rule.target
		}
		binding := e.Binding{Gesture: rule.gesture, Action: a}
		if rule.gesture == "text.tab" {
			binding.When = func(s *p.Scope) bool { return s.Can(e.WidthMode) && s.Can(e.Connectable) }
		}
		if rule.held != "" {
			binding.Held = []string{rule.held}
		}
		id := g.ID("prg:gesture." + rule.name)
		release, err := c.Gestures.Register("prg", id, binding)
		if err != nil {
			group.Close()
			return nil, err
		}
		group.Add(release)
	}
	pen, err := c.Tools.Register("prg", "prg:tool.pen", e.Tool{Title: "画笔", Icon: "pen", Begin: beginPen})
	if err != nil {
		group.Close()
		return nil, err
	}
	group.Add(pen)
	cut, err := c.Tools.Register("prg", "prg:tool.cut", e.Tool{Title: "切割", Icon: "cut", MatchDrag: cutStarts, Begin: beginCut})
	if err != nil {
		group.Close()
		return nil, err
	}
	group.Add(cut)
	reshape, err := c.Tools.Register("prg", "prg:tool.reshape", e.Tool{Title: "调整连线", Icon: "route", MatchDrag: reshapeStarts, Begin: beginReshape})
	if err != nil {
		group.Close()
		return nil, err
	}
	group.Add(reshape)
	if err := registerEditors(c, &group); err != nil {
		group.Close()
		return nil, err
	}
	if err := commands(c, &group); err != nil {
		group.Close()
		return nil, err
	}
	return group.Close, nil
}
