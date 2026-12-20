package workbench

import (
	"cmp"
	"slices"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	e "github.com/graphif/project-graph/internal/editor"
	r "github.com/graphif/project-graph/internal/render"
)

type groupTitle struct {
	box      ui.Rect
	text     string
	color    s.Color
	radius   float32
	selected bool
	depth    int
}

func (d *painter) groupFrame(item r.Item, box ui.Rect, fill, stroke, selected s.Color, width float32) {
	p, z := d.brush, d.zoom
	v := d.stage.View
	shape := item.Shape
	radius := float32(shape.Radius)
	fill = p.Theme().Resolve(fill)
	if shape.ExpandedSize.X > 0 && shape.ExpandedSize.Y > 0 {
		outer := expandRect(box, 4*z)
		p.Fill(outer, fill, radius+4*z)
		p.Border(outer, stroke, width, radius+4*z)
		if item.Selected {
			expanded := box
			expanded.W = float32(shape.ExpandedSize.X) * z
			expanded.H = float32(shape.ExpandedSize.Y) * z
			p.StrokeDashed(expanded, selected, radius, max(1, 1.5*z))
		}
	} else if d.stage.Style.FillGroups {
		body := fill
		body.A = min(128, body.A)
		p.Fill(box, body, radius)
	} else if shape.Text != "" && fill.A > 0 {
		strip := box
		strip.H = min(float32(shape.Header)*z, box.H)
		p.Clip(strip, 0, func() { p.Fill(box, fill, radius) })
	}
	if item.Selected && shape.Locked && v.Editing != item.Object.ID {
		x, y := box.X+box.W, box.Y
		corner := (&ui.Path{}).MoveTo(x, y).LineTo(x-box.W/4, y).LineTo(x, y+box.H/4).Close()
		p.FillPath(corner, s.Palette.Accent.Alpha(.35))
	}
	if !item.Summary || v.Editing == item.Object.ID || !item.Selected && max(box.W, box.H) < 20 {
		return
	}
	title := groupTitle{box: box, color: fill, radius: radius, text: shape.Text, selected: item.Selected}
	for parent := item.Object.Parent; parent != ""; {
		ancestor := v.Scene.Nodes.Get(parent)
		if ancestor == nil {
			break
		}
		title.depth++
		parent = ancestor.Object.Parent
	}
	d.titles = append(d.titles, title)
}

// Both immediate painting and replay draw titles after the contained objects.
// Wrapping an existing group can put its parent later in document order.
func (d *painter) finishObjects() {
	d.flush()
	if len(d.titles) > 0 {
		slices.SortStableFunc(d.titles, func(a, b groupTitle) int { return cmp.Compare(b.depth, a.depth) })
		for _, title := range d.titles {
			d.groupTitle(title)
		}
		clear(d.titles)
		d.titles = d.titles[:0]
	}
	v := d.stage.View
	if v.Editing != "" && !d.stage.Style.HideEditHints {
		if n := v.Scene.Nodes.Get(v.Editing); n != nil && v.Catalog.Types.Can(n.Object, e.WidthMode) {
			d.editHints(d.rect(v.Scene.Bounds(n.Object.ID)))
		}
	}
}

func (d *painter) groupTitle(title groupTitle) {
	p, box := d.brush, title.box
	bg := p.Theme().Resolve(s.Palette.Background)
	mask, ink := title.color, contrast(bg)
	if mask.A == 255 {
		ink = contrast(mask)
	} else if mask.A == 0 {
		mask = bg
	}
	mask.A = 255
	mask = mask.Alpha(float32(fallback(d.stage.Style.GroupOpacity, .5)))
	layout := func(size float32) *ui.TextLayout {
		return p.ShapeText(title.text, s.Of(s.FontSize(size), s.LineHeight(1)), 0)
	}
	if d.stage.Style.GroupTitles == "top" {
		if title.text == "" || max(box.W, box.H) < 20 {
			return
		}
		label := layout(10 * (1 + d.zoom))
		badge := ui.Rect{X: box.X, Y: box.Y - label.Height, W: label.Width, H: label.Height}
		p.Fill(expandRect(badge, 2), mask, 2)
		p.Border(expandRect(badge, 2), s.Palette.TextMuted, max(.5, 2*d.zoom), 2)
		p.Text(label, badge.X, badge.Y, ink)
		return
	}
	p.Fill(box, mask, title.radius)
	if title.text == "" {
		return
	}
	base := layout(100)
	scale := min(box.W/max(1, base.Width), box.H/max(1, base.Height))
	size := min(scale*90, .8*max(box.W, box.H), 512)
	if !title.selected && size < 6 {
		return
	}
	label := layout(max(1, size))
	p.Text(label, box.X+(box.W-label.Width)/2, box.Y+(box.H-label.Height)/2, ink)
}

func (d *painter) brackets(box ui.Rect) {
	inner := expandRect(box, -10*d.zoom)
	if inner.W <= 0 || inner.H <= 0 {
		return
	}
	x0, y0 := inner.X, inner.Y
	x1, y1 := x0+inner.W, y0+inner.H
	mid := inner.Center().X
	path := (&ui.Path{}).MoveTo(x0, y1).LineTo(x0, y0).LineTo(mid, y0)
	path.MoveTo(x1, y0).LineTo(x1, y1).LineTo(mid, y1)
	d.brush.StrokePath(path, 6*d.zoom, s.Palette.Success.Alpha(.5))
}

func (d *painter) editHints(box ui.Rect) {
	v := d.stage.View
	lineBreak, submit := editKeys(v.Behavior)
	first := enterLabel(lineBreak) + " 换行"
	if v.Behavior.TabIndent {
		first += "    Tab 缩进"
	} else if _, ok := v.Resolve("text.tab"); ok {
		first += "    Tab 创建子节点"
	}
	line := func(text string, y, size float32, ink s.Color) {
		layout := d.brush.ShapeText(text, s.FontSize(size), 0)
		x := min(box.Center().X-layout.Width/2, d.area.X+d.area.W-layout.Width-6)
		x = max(x, d.area.X+6)
		y -= layout.Height / 2
		if y < d.area.Y || y+layout.Height > d.area.Y+d.area.H {
			return
		}
		d.brush.Fill(ui.Rect{X: x - 4, Y: y - 1, W: layout.Width + 8, H: layout.Height + 2}, s.Palette.Background.Alpha(.87), 3)
		d.brush.Text(layout, x, y, ink)
	}
	line("正在编辑", box.Y-36, 14, s.Palette.Accent.Alpha(.8))
	ink := s.Palette.TextMuted.Alpha(.85)
	line(first, box.Y+box.H+36, 15, ink)
	second := enterLabel(submit) + " 或 Esc 结束编辑"
	if v.Behavior.EscapeCancels {
		second = enterLabel(submit) + " 提交    Esc 取消"
	}
	line(second, box.Y+box.H+62, 15, ink)
}
