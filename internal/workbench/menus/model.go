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
	Title   string `json:"title,omitempty"`
	Icon    string `json:"icon,omitempty"`
	When    string `json:"when,omitempty"`
	Submenu p.ID   `json:"submenu,omitempty"`
	Dynamic p.ID   `json:"dynamic,omitempty"`
	Target  string `json:"target,omitempty"`
}
type Definition struct {
	Surface Surface `json:"surface"`
	Title   string  `json:"title"`
	Icon    string  `json:"icon"`
	Items   []p.ID  `json:"items"`
	Radius  float64 `json:"radius,omitempty"`
}
type Provider func(context.Context, p.Invocation) ([]Entry, error)
type Catalog struct {
	Commands  *p.Commands
	Mounts    p.Registry[Mount]
	Entries   p.Registry[Entry]
	Menus     p.Registry[Definition]
	Providers p.Registry[Provider]
}
type Overrides struct {
	Hidden  map[p.ID]bool          `json:"hidden,omitempty"`
	Removed map[p.ID]map[p.ID]bool `json:"removed,omitempty"`
	Items   map[p.ID][]p.ID        `json:"items,omitempty"`
	Entries map[p.ID]Entry         `json:"entries,omitempty"`
}
type Item struct {
	Entry
	Shortcut         string
	Enabled, Checked bool
	Children         []Item
}

func (c *Catalog) Resolve(ctx context.Context, id p.ID, in p.Invocation, opts Overrides) ([]Item, error) {
	return c.resolve(ctx, id, in, opts, map[p.ID]bool{})
}
func (c *Catalog) resolve(ctx context.Context, id p.ID, in p.Invocation, opts Overrides, stack map[p.ID]bool) ([]Item, error) {
	if stack[id] {
		return nil, fmt.Errorf("子菜单循环 %s", id)
	}
	def, ok := c.Menus.Get(id)
	if !ok {
		return nil, nil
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
		if opts.Hidden[entry.ID] || entry.ID == "" {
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
			for _, child := range children {
				if child.Dynamic != "" {
					return fmt.Errorf("动态菜单不能递归加载")
				}
				if err := add(child); err != nil {
					return err
				}
			}
			return nil
		case entry.Submenu != "":
			children, err := c.resolve(ctx, entry.Submenu, in, opts, stack)
			if err != nil {
				return err
			}
			if len(children) == 0 {
				return nil
			}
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
			item.Enabled = c.Commands.Available(entry.Action, in)
			item.Shortcut = in.Keys.Shortcut(c.Commands, in, entry.Action)
			item.Checked = cmd.Checked != nil && cmd.Checked.Allows(in.Scope)
		}
		result = append(result, item)
		return nil
	}
	for _, key := range ids {
		n := len(result)
		entry, ok := opts.Entries[key]
		if !ok {
			entry, _ = c.Entries.Get(key)
		}
		if opts.Removed[id][key] {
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
	return result, nil
}
func (c *Catalog) Validate(opts Overrides) error {
	for key, item := range opts.Entries {
		if key != item.ID || key.Validate() != nil {
			return fmt.Errorf("入口 ID 无效 %s", key)
		}
		if _, err := p.Compile(item.When); err != nil {
			return err
		}
		if cmd, ok := c.Commands.Get(item.Command); ok && cmd.Validate != nil {
			if err := cmd.Validate(item.Args); err != nil {
				return err
			}
		}
	}
	for _, id := range c.Menus.IDs() {
		_, err := c.Resolve(context.Background(), id, p.Invocation{Scope: &p.Scope{}}, opts)
		if err != nil {
			return err
		}
	}
	return nil
}

type Session struct {
	Menu         p.ID
	Surface      Surface
	Input        p.Invocation
	Items        []Item
	Trigger      string
	X, Y, Radius float64
	Active       int
	Closed       bool
}

func (s *Session) Move(x, y float64) {
	if s.Closed || len(s.Items) == 0 {
		return
	}
	dx, dy := x-s.X, y-s.Y
	if math.Hypot(dx, dy) < 24 {
		s.Active = -1
		return
	}
	step := math.Pi * 2 / float64(len(s.Items))
	angle := math.Atan2(dy, dx) + math.Pi/2
	if s.Active >= 0 && math.Abs(math.Remainder(angle-float64(s.Active)*step, 2*math.Pi)) < step*.55 {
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
	if !item.Enabled || !c.Commands.Available(item.Action, now) {
		return Entry{}, false
	}
	cond, err := p.Compile(item.When)
	if err != nil || !cond.Allows(now.Scope) {
		return Entry{}, false
	}
	return item.Entry, true
}
