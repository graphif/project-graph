package menus

import (
	"fmt"
	"maps"
	"slices"

	g "github.com/graphif/project-graph/internal/graph"
	p "github.com/graphif/project-graph/internal/platform"
)

// Position identifies the insertion point before Index, or a fixed pie slot.
type Position struct {
	Menu  p.ID
	Index int
}

type Layout struct {
	Catalog *Catalog
	Options *Overrides
}

func (c *Catalog) Edit(opts *Overrides) *Layout {
	if opts.Items == nil {
		opts.Items = map[p.ID][]p.ID{}
	}
	if opts.Entries == nil {
		opts.Entries = map[p.ID]Entry{}
	}
	if opts.Local == nil {
		opts.Local = map[p.ID]map[p.ID]Entry{}
	}
	if opts.Removed == nil {
		opts.Removed = map[p.ID]map[p.ID]bool{}
	}
	if opts.Definitions == nil {
		opts.Definitions = map[p.ID]Definition{}
	}
	if opts.Baseline == nil {
		opts.Baseline = map[p.ID][]p.ID{}
	}
	return &Layout{c, opts}
}

func (l *Layout) Definition(id p.ID) Definition {
	def, _ := l.Catalog.Definition(id, *l.Options)
	return def
}

func (l *Layout) Items(id p.ID) []p.ID {
	ids, _ := l.Catalog.Order(id, *l.Options)
	return ids
}

func (l *Layout) At(pos Position) Entry {
	items := l.Items(pos.Menu)
	if pos.Index < 0 || pos.Index >= len(items) {
		return Entry{}
	}
	id := items[pos.Index]
	entry, ok := l.Catalog.Entry(pos.Menu, id, *l.Options)
	if !ok {
		return Entry{ID: id}
	}
	entry.Hidden = entry.Hidden || l.Options.Hidden[id]
	entry.Args = maps.Clone(entry.Args)
	return entry
}

func (l *Layout) SetItems(id p.ID, items []p.ID) {
	opts := l.Options
	if _, ok := opts.Baseline[id]; !ok {
		opts.Baseline[id] = slices.Clone(l.Definition(id).Items)
	}
	// Remember removal of mounted entries even across extension reloads.
	for _, key := range l.Items(id) {
		if key != "" && key.Owner() != "user" && !slices.Contains(items, key) {
			if opts.Removed[id] == nil {
				opts.Removed[id] = map[p.ID]bool{}
			}
			opts.Removed[id][key] = true
		}
	}
	for _, key := range items {
		delete(opts.Removed[id], key)
	}
	opts.Items[id] = slices.Clone(items)
}

func (l *Layout) Set(menu p.ID, item Entry) {
	opts := l.Options
	// Keep the initial command, arguments and presentation available to a
	// single-item reset, even when the user later replaces the command.
	if _, exists := opts.Entries[item.ID]; !exists && item.ID.Owner() == "user" {
		original := item
		original.Ref = ""
		original.Args = maps.Clone(item.Args)
		opts.Entries[item.ID] = original
		if item.Ref == "" {
			return
		}
	}
	item.Args = maps.Clone(item.Args)
	if item.Ref != "" {
		shared := item
		shared.ID, shared.Ref, shared.Hidden = item.Ref, "", false
		opts.Entries[shared.ID] = shared
		item = Entry{ID: item.ID, Ref: item.Ref, Hidden: item.Hidden}
	}
	if opts.Local[menu] == nil {
		opts.Local[menu] = map[p.ID]Entry{}
	}
	opts.Local[menu][item.ID] = item
}

func (l *Layout) ResetEntry(pos Position) {
	item := l.At(pos)
	delete(l.Options.Hidden, item.ID)
	delete(l.Options.Local[pos.Menu], item.ID)
}

func (l *Layout) NewMenu(def Definition) p.ID {
	id := p.ID("user:menu." + g.NewID())
	l.Options.Definitions[id] = def
	return id
}

// Prune only discards unreachable user data. Keep locations belonging to
// absent providers so that reinstalling an extension restores their order.
func (l *Layout) Prune() {
	opts := l.Options
	menus, entries := map[p.ID]bool{}, map[p.ID]bool{}
	var visit func(p.ID)
	visit = func(id p.ID) {
		if id == "" || menus[id] {
			return
		}
		menus[id] = true
		keys := append(slices.Clone(l.Definition(id).Items), opts.Items[id]...)
		for key := range opts.Local[id] {
			keys = append(keys, key)
		}
		for _, key := range keys {
			entries[key] = true
			for _, item := range []Entry{opts.Entries[key], opts.Local[id][key]} {
				if item.Ref != "" {
					entries[item.Ref] = true
					visit(opts.Entries[item.Ref].Submenu)
				}
				visit(item.Submenu)
			}
		}
	}
	for _, id := range l.Catalog.Menus.IDs() {
		visit(id)
	}
	for id := range opts.Items {
		if id.Owner() != "user" {
			visit(id)
		}
	}
	for id, entries := range opts.Local {
		if len(entries) == 0 {
			delete(opts.Local, id)
		} else if id.Owner() != "user" {
			visit(id)
		}
	}
	for id, def := range opts.Definitions {
		if !def.Nested {
			visit(id)
		}
	}
	for id := range opts.Definitions {
		if id.Owner() == "user" && !menus[id] {
			delete(opts.Definitions, id)
			delete(opts.Items, id)
			delete(opts.Local, id)
			delete(opts.Baseline, id)
			delete(opts.Removed, id)
		}
	}
	for id := range opts.Entries {
		if id.Owner() == "user" && !entries[id] {
			delete(opts.Entries, id)
		}
	}
	for id, removed := range opts.Removed {
		if len(removed) == 0 {
			delete(opts.Removed, id)
		}
	}
}

func (l *Layout) wouldCycle(id, target p.ID, visited map[p.ID]bool) bool {
	if id == "" {
		return false
	}
	if id == target {
		return true
	}
	// Shared descendants are fine, but a back edge would make cloning recurse forever.
	if active, seen := visited[id]; seen {
		return active
	}
	visited[id] = true
	for _, key := range l.Items(id) {
		item, _ := l.Catalog.Entry(id, key, *l.Options)
		if l.wouldCycle(item.Submenu, target, visited) {
			return true
		}
	}
	visited[id] = false
	return false
}

func (l *Layout) check(pos Position, entry Entry) error {
	def := l.Definition(pos.Menu)
	size := len(l.Items(pos.Menu))
	if def.Surface == "" || pos.Index < 0 || pos.Index > size || def.Surface == Pie && pos.Index == size {
		return fmt.Errorf("请选择有效的放置位置")
	}
	if entry.Placeholder() {
		return fmt.Errorf("请先启用提供此菜单入口的扩展")
	}
	if def.Surface == Pie && (entry.Separator || entry.Dynamic != "") {
		return fmt.Errorf("槽位只能放置一个命令或子盘")
	}
	if entry.Submenu != "" {
		child := l.Definition(entry.Submenu)
		if (child.Surface == Pie) != (def.Surface == Pie) {
			return fmt.Errorf("饼盘和普通菜单不能互相嵌套")
		}
	}
	if l.wouldCycle(entry.Submenu, pos.Menu, map[p.ID]bool{}) {
		return fmt.Errorf("不能将菜单放进它自身或它的子菜单")
	}
	return nil
}

func (l *Layout) Insert(pos Position, item Entry) error {
	if err := l.check(pos, item); err != nil {
		return err
	}
	ids := l.Items(pos.Menu)
	item.ID = p.ID("user:item." + g.NewID())
	if l.Definition(pos.Menu).Surface == Pie {
		delete(l.Options.Local[pos.Menu], ids[pos.Index])
		ids[pos.Index] = item.ID
	} else {
		ids = slices.Insert(ids, pos.Index, item.ID)
	}
	l.Set(pos.Menu, item)
	l.SetItems(pos.Menu, ids)
	return nil
}

func (l *Layout) Remove(pos Position) {
	ids := l.Items(pos.Menu)
	if pos.Index < 0 || pos.Index >= len(ids) {
		return
	}
	delete(l.Options.Local[pos.Menu], ids[pos.Index])
	if l.Definition(pos.Menu).Surface == Pie {
		ids[pos.Index] = ""
	} else {
		ids = slices.Delete(ids, pos.Index, pos.Index+1)
	}
	l.SetItems(pos.Menu, ids)
}

func (l *Layout) Move(from, to Position) (Position, error) {
	entry := l.At(from)
	if entry.ID == "" {
		return from, fmt.Errorf("请选择要移动的入口")
	}
	if err := l.check(to, entry); err != nil {
		return from, err
	}
	ids := l.Items(from.Menu)
	if from.Menu != to.Menu {
		if l.Definition(from.Menu).Surface == Pie || l.Definition(to.Menu).Surface == Pie {
			return from, fmt.Errorf("请在当前饼盘中交换槽位")
		}
		next := l.Items(to.Menu)
		if slices.Contains(next, entry.ID) {
			if err := l.Insert(to, entry); err != nil {
				return from, err
			}
		} else {
			if _, ok := l.Options.Local[from.Menu][entry.ID]; ok {
				l.Set(to.Menu, entry)
			}
			l.SetItems(to.Menu, slices.Insert(next, to.Index, entry.ID))
		}
		l.Remove(from)
		return to, nil
	}
	if l.Definition(from.Menu).Surface == Pie {
		ids[from.Index], ids[to.Index] = ids[to.Index], ids[from.Index]
	} else {
		ids = slices.Delete(ids, from.Index, from.Index+1)
		if to.Index > from.Index {
			to.Index--
		}
		ids = slices.Insert(ids, to.Index, entry.ID)
	}
	l.SetItems(from.Menu, ids)
	return to, nil
}

func (l *Layout) cloneMenu(id p.ID) p.ID {
	def, ok := l.Catalog.Definition(id, *l.Options)
	if !ok {
		return id
	}
	def.Trigger = ""
	def.Nested = true
	def.Items = l.Items(id)
	dest := l.NewMenu(def)
	for i, key := range def.Items {
		item, ok := l.Catalog.Entry(id, key, *l.Options)
		if !ok {
			continue
		}
		item.ID, item.Ref = p.ID("user:item."+g.NewID()), ""
		if item.Submenu != "" {
			item.Submenu = l.cloneMenu(item.Submenu)
		}
		def.Items[i] = item.ID
		l.Set(dest, item)
	}
	return dest
}

func (l *Layout) Duplicate(from, to Position, link bool) error {
	item := l.At(from)
	if item.ID == "" {
		return fmt.Errorf("请选择要复制的入口")
	}
	if err := l.check(to, item); err != nil {
		return err
	}
	if link {
		if item.Ref == "" {
			item.Ref = p.ID("user:shared." + g.NewID())
			l.Set(from.Menu, item)
		}
	} else {
		item.Ref = ""
		if item.Submenu != "" {
			item.Submenu = l.cloneMenu(item.Submenu)
		}
	}
	return l.Insert(to, item)
}

func (l *Layout) Reset(id p.ID) {
	opts := l.Options
	visited := map[p.ID]bool{}
	var reset func(p.ID)
	reset = func(id p.ID) {
		if visited[id] {
			return
		}
		visited[id] = true
		delete(opts.Items, id)
		delete(opts.Removed, id)
		delete(opts.Baseline, id)
		delete(opts.Local, id)
		if _, builtin := l.Catalog.Menus.Get(id); builtin {
			delete(opts.Definitions, id)
		}
		for _, key := range l.Items(id) {
			delete(opts.Hidden, key)
			item, _ := l.Catalog.Entry(id, key, *opts)
			if item.Submenu != "" {
				reset(item.Submenu)
			}
		}
	}
	reset(id)
}
