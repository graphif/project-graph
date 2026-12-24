package menus

import (
	"context"
	"fmt"
	"math"
	"slices"

	p "github.com/graphif/project-graph/internal/platform"
)

type Surface string

const (
	Bar   Surface = "bar"
	Popup Surface = "context"
	Pie   Surface = "pie"
)

type Entry struct {
	ID p.ID `json:"id"`
	p.Action
	Title      string `json:"title,omitempty"`
	ShortTitle string `json:"shortTitle,omitempty"`
	Icon       string `json:"icon,omitempty"`
	When       string `json:"when,omitempty"`
	Submenu    p.ID   `json:"submenu,omitempty"`
	Dynamic    p.ID   `json:"dynamic,omitempty"`
	Target     string `json:"target,omitempty"`
	Separator  bool   `json:"separator,omitempty"`
	Layout     string `json:"layout,omitempty"`
	Columns    int    `json:"columns,omitempty"`
	Swatch     string `json:"swatch,omitempty"`
	Hidden     bool   `json:"hidden,omitempty"`
	Ref        p.ID   `json:"ref,omitempty"`
}

// A disabled provider can leave just its ID in a customized menu order.
func (e Entry) Placeholder() bool {
	return e.ID != "" && e.Command == "" && e.Submenu == "" && e.Dynamic == "" && e.Ref == "" && !e.Separator
}

type Definition struct {
	Surface          Surface `json:"surface"`
	Title            string  `json:"title"`
	Icon             string  `json:"icon"`
	Items            []p.ID  `json:"items"`
	Radius           float64 `json:"radius,omitempty"`
	DeadZone         float64 `json:"deadZone,omitempty"`
	Angle            float64 `json:"angle,omitempty"`
	CounterClockwise bool    `json:"counterClockwise,omitempty"`
	Disabled         bool    `json:"disabled,omitempty"`
	When             string  `json:"when,omitempty"`
	Trigger          string  `json:"trigger,omitempty"`
	Nested           bool    `json:"nested,omitempty"`
}
type Provider func(context.Context, p.Invocation) ([]Entry, error)
type Catalog struct {
	Commands  *p.Commands
	Mounts    p.Registry[Mount]
	Entries   p.Registry[Entry]
	Menus     p.Registry[Definition]
	Providers p.Registry[Provider]
	Target    func(p.Invocation, string) (p.Invocation, bool)
}
type Overrides struct {
	Hidden      map[p.ID]bool           `json:"hidden,omitempty"`
	Removed     map[p.ID]map[p.ID]bool  `json:"removed,omitempty"`
	Items       map[p.ID][]p.ID         `json:"items,omitempty"`
	Entries     map[p.ID]Entry          `json:"entries,omitempty"`
	Local       map[p.ID]map[p.ID]Entry `json:"local,omitempty"`
	Definitions map[p.ID]Definition     `json:"definitions,omitempty"`
	Baseline    map[p.ID][]p.ID         `json:"baseline,omitempty"`
}

// RenameEntry updates persisted references, including local customizations and
// the baseline used to merge newly contributed entries into an edited menu.
func (o *Overrides) RenameEntry(old, id p.ID) {
	if old == id {
		return
	}
	rename := func(items []p.ID) {
		for i, key := range items {
			if key == old {
				items[i] = id
			}
		}
	}
	for _, items := range o.Items {
		rename(items)
	}
	for _, items := range o.Baseline {
		rename(items)
	}
	for _, def := range o.Definitions {
		rename(def.Items)
	}
	flags := func(values map[p.ID]bool) {
		if value, ok := values[old]; ok {
			values[id] = value
			delete(values, old)
		}
	}
	flags(o.Hidden)
	for _, values := range o.Removed {
		flags(values)
	}
	entries := func(values map[p.ID]Entry) {
		for key, entry := range values {
			if entry.Ref == old {
				entry.Ref = id
				values[key] = entry
			}
			if key == old {
				entry.ID = id
				values[id] = entry
				delete(values, old)
			}
		}
	}
	entries(o.Entries)
	for _, values := range o.Local {
		entries(values)
	}
}

type Item struct {
	Entry
	Shortcut         string
	Enabled, Checked bool
	Children         []Item
}

func (c *Catalog) Resolve(ctx context.Context, id p.ID, in p.Invocation, opts Overrides) ([]Item, error) {
	return c.resolve(ctx, id, in, opts, map[p.ID]bool{}, false)
}
func (c *Catalog) resolve(ctx context.Context, id p.ID, in p.Invocation, opts Overrides, stack map[p.ID]bool, grid bool) ([]Item, error) {
	if stack[id] {
		return nil, fmt.Errorf("子菜单循环 %s", id)
	}
	def, ok := c.Definition(id, opts)
	if !ok || def.Disabled {
		return nil, nil
	}
	visible, err := p.Compile(def.When)
	if err != nil || !visible.Allows(in.Scope) {
		return nil, err
	}
	stack[id] = true
	defer delete(stack, id)
	ids, err := c.Order(id, opts)
	if err != nil {
		return nil, err
	}
	if def.Surface == Pie && (len(ids) > 32 || len(ids) == 0) {
		return nil, fmt.Errorf("饼盘需要 1 至 32 个槽位")
	}
	var result []Item
	var add func(Entry) error
	add = func(entry Entry) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if entry.Hidden || opts.Hidden[entry.ID] || entry.ID == "" {
			return nil
		}
		cond, err := p.Compile(entry.When)
		if err != nil {
			return err
		}
		if !cond.Allows(in.Scope) {
			return nil
		}
		item := Item{Entry: entry}
		switch {
		case entry.Separator:
			// A separator occupies one cell in a grid, including its corners.
			if !grid && (len(result) == 0 || result[len(result)-1].Separator) {
				return nil
			}
		case entry.Dynamic != "":
			provider, ok := c.Providers.Get(entry.Dynamic)
			if !ok {
				return nil
			}
			children, err := provider(ctx, in)
			if err != nil {
				return err
			}
			if err := ctx.Err(); err != nil {
				return err
			}
			if _, ok := c.Providers.Get(entry.Dynamic); !ok {
				return nil
			}
			start := len(result)
			for _, child := range children {
				if child.Dynamic != "" {
					return fmt.Errorf("动态菜单不能递归加载")
				}
				if err := add(child); err != nil {
					return err
				}
			}
			if len(result) == start || entry.Layout == "" {
				return nil
			}
			item.Title, item.Icon = c.Label(entry)
			item.Children = slices.Clone(result[start:])
			result = result[:start]
			item.Enabled = true
		case entry.Submenu != "":
			children, err := c.resolve(ctx, entry.Submenu, in, opts, stack, entry.Layout == "grid")
			if err != nil {
				return err
			}
			if len(children) == 0 {
				return nil
			}
			item.Title, item.Icon = c.Label(entry)
			item.Children = children
			item.Enabled = true
		default:
			cmd, ok := c.Commands.Get(entry.Command)
			if !ok || cmd.Run == nil && len(cmd.Macro) == 0 {
				return nil
			}
			if item.Title == "" {
				item.Title = cmd.Title
			}
			if item.Icon == "" {
				item.Icon = cmd.Icon
			}
			target, valid := c.ForTarget(in, entry.Target)
			item.Enabled = valid && c.Commands.Available(entry.Action, target)
			if valid {
				item.Shortcut = target.Keys.Shortcut(c.Commands, target, entry.Action)
				item.Checked = cmd.Checked != nil && cmd.Checked.Allows(target.Scope)
			}
		}
		result = append(result, item)
		return nil
	}
	for _, key := range ids {
		n := len(result)
		entry, ok := c.Entry(id, key, opts)
		if !ok || opts.Removed[id][key] {
			entry = Entry{}
		}
		if err := add(entry); err != nil {
			return nil, err
		}
		if def.Surface == Pie {
			if n == len(result) {
				result = append(result, Item{})
			} else if n+1 != len(result) {
				return nil, fmt.Errorf("一个槽位只能容纳一个入口")
			}
		}
	}
	if grid && !slices.ContainsFunc(result, func(item Item) bool { return !item.Separator }) {
		return nil, nil
	}
	if !grid && len(result) > 0 && result[len(result)-1].Separator {
		result = result[:len(result)-1]
	}
	return result, nil
}
func (c *Catalog) ForTarget(in p.Invocation, target string) (p.Invocation, bool) {
	if c.Target == nil || target == "" || target == "selection" {
		return in, true
	}
	return c.Target(in, target)
}

func (c *Catalog) Definition(id p.ID, opts Overrides) (Definition, bool) {
	base, registered := c.Menus.Get(id)
	def, custom := opts.Definitions[id]
	if !custom {
		return base, registered
	}
	if registered {
		def.Surface, def.Items = base.Surface, base.Items
	}
	return def, true
}

// Entry resolves one occurrence. Editing a registered command in a submenu
// must not rename every other use of that command.
func (c *Catalog) Entry(menu, key p.ID, opts Overrides) (Entry, bool) {
	item, ok := opts.Entries[key]
	if !ok {
		item, ok = c.Entries.Get(key)
	}
	if !ok {
		return Entry{}, false
	}
	if local, changed := opts.Local[menu][key]; changed {
		item = local
	}
	if item.Ref != "" {
		shared, exists := opts.Entries[item.Ref]
		if !exists || shared.Ref != "" {
			return Entry{}, false
		}
		shared.ID, shared.Ref, shared.Hidden = key, item.Ref, item.Hidden
		item = shared
	}
	return item, ok
}

func (c *Catalog) Label(item Entry) (string, string) {
	title, icon := item.Title, item.Icon
	switch {
	case item.Separator:
		return "分隔线", "separator"
	case item.Dynamic != "":
		if title == "" {
			title = string(item.Dynamic)
		}
		if icon == "" {
			icon = "refresh"
		}
	case item.Submenu != "":
		if title == "" {
			title = "子菜单"
		}
		if icon == "" {
			icon = "folder"
		}
	default:
		cmd, _ := c.Commands.Get(item.Command)
		if title == "" {
			title = cmd.Title
		}
		if icon == "" {
			icon = cmd.Icon
		}
		if title == "" {
			title = string(item.Command)
		}
		if icon == "" {
			icon = "commands"
		}
	}
	return title, icon
}

type Session struct {
	Layout       Definition
	Menu         p.ID
	Surface      Surface
	Input        p.Invocation
	Items        []Item
	Trigger      string
	X, Y, Radius float64
	Active       int
	Closed       bool
}

func (d Definition) PieRadius() float64 {
	if d.Radius == 0 {
		return 146
	}
	return max(64, d.Radius)
}

func (d Definition) origin() float64 { return (d.Angle - 90) * math.Pi / 180 }

func (d Definition) step(count int) float64 {
	angle := math.Pi * 2 / float64(max(count, 1))
	if d.CounterClockwise {
		return -angle
	}
	return angle
}

// SlotOffset is shared by the live pie, its preview and directional hit testing.
func (d Definition) SlotOffset(i, count int, radius float64) (float32, float32) {
	angle := d.origin() + float64(i)*d.step(count)
	return float32(radius * math.Cos(angle)), float32(radius * math.Sin(angle))
}

func (s *Session) Move(x, y float64) {
	if s.Closed || len(s.Items) == 0 {
		return
	}
	dx, dy := x-s.X, y-s.Y
	deadZone := s.Layout.DeadZone
	if deadZone == 0 {
		deadZone = 24
	}
	if math.Hypot(dx, dy) < deadZone {
		s.Active = -1
		return
	}
	step := s.Layout.step(len(s.Items))
	angle := math.Remainder(math.Atan2(dy, dx)-s.Layout.origin(), 2*math.Pi)
	if s.Active >= 0 && math.Abs(math.Remainder(angle-float64(s.Active)*step, 2*math.Pi)) < math.Abs(step)*.55 {
		return
	}
	s.Active = (int(math.Round(angle/step)) + len(s.Items)) % len(s.Items)
}
func (s *Session) Locate(width, height float64) (float64, float64, float64) {
	radius := min(s.Radius, (width-120)/2, (height-56)/2)
	if radius < 62 {
		return 0, 0, 0
	}
	return min(width-radius-58, max(radius+58, s.X)), min(height-radius-28, max(radius+28, s.Y)), radius
}
func (s *Session) Select(i int) {
	if i < 0 || i >= len(s.Items) {
		s.Active = -1
		return
	}
	s.Active = i
}
func (s *Session) Step(direction int) {
	if s.Closed || len(s.Items) == 0 {
		return
	}
	i := s.Active
	if i < 0 && direction < 0 {
		i = 0
	}
	for range s.Items {
		i = (i + direction + len(s.Items)) % len(s.Items)
		if s.Items[i].Enabled {
			s.Active = i
			return
		}
	}
	s.Active = -1
}
func (s *Session) Confirm(key string, now p.Invocation, c *Catalog) (Entry, bool) {
	if s.Closed || key != s.Trigger {
		return Entry{}, false
	}
	s.Closed = true
	if now.Editor != s.Input.Editor || now.Document != s.Input.Document || !slices.Equal(now.Selection, s.Input.Selection) || s.Active < 0 || s.Active >= len(s.Items) {
		return Entry{}, false
	}
	item := s.Items[s.Active]
	target, valid := c.ForTarget(now, item.Target)
	if !valid || !item.Enabled || !c.Commands.Available(item.Action, target) {
		return Entry{}, false
	}
	cond, err := p.Compile(item.When)
	if err != nil || !cond.Allows(now.Scope) {
		return Entry{}, false
	}
	return item.Entry, true
}
