package menus

import (
	"context"
	"fmt"
	"slices"

	p "github.com/graphif/project-graph/internal/platform"
	"github.com/graphif/project-graph/sdk"
)

type Mount struct {
	Menu, Entry, Before, After p.ID
	Slot                       *int
}

// Order merges new contributions into an existing layout using stable entry IDs.
func (c *Catalog) Order(id p.ID, opts Overrides) ([]p.ID, error) {
	def, found := c.Definition(id, opts)
	if !found {
		return nil, nil
	}
	base, custom := opts.Items[id]
	if !custom {
		base = def.Items
	}
	ids := slices.Clone(base)
	if baseline, ok := opts.Baseline[id]; custom && ok && def.Surface != Pie {
		// Only newly contributed defaults join an existing user order.
		for i, key := range def.Items {
			if slices.Contains(baseline, key) || slices.Contains(ids, key) || opts.Removed[id][key] {
				continue
			}
			pos := len(ids)
			for _, following := range def.Items[i+1:] {
				if at := slices.Index(ids, following); at >= 0 {
					pos = at
					break
				}
			}
			ids = slices.Insert(ids, pos, key)
		}
	}
	var pending []Mount
	seen := map[p.ID]bool{}
	for _, key := range c.Mounts.IDs() {
		m, ok := c.Mounts.Get(key)
		if !ok || m.Menu != id || opts.Removed[id][m.Entry] {
			continue
		}
		if seen[m.Entry] || m.Before != "" && m.After != "" || m.Entry == m.After || m.Entry == m.Before {
			return nil, fmt.Errorf("菜单位置冲突 %s", key)
		}
		seen[m.Entry] = true
		if slices.Contains(ids, m.Entry) {
			continue
		}
		if def.Surface == Pie {
			if custom && m.Slot != nil && *m.Slot >= len(ids) && *m.Slot < len(def.Items) {
				continue
			}
			if m.Slot == nil || *m.Slot < 0 || *m.Slot >= len(ids) {
				return nil, fmt.Errorf("槽位越界 %s", key)
			}
			if ids[*m.Slot] != "" {
				if custom {
					continue
				}
				return nil, fmt.Errorf("饼盘槽位已有入口 %s", key)
			}
			ids[*m.Slot] = m.Entry
			continue
		}
		if m.Slot != nil {
			return nil, fmt.Errorf("仅饼盘支持槽位 %s", key)
		}
		pending = append(pending, m)
	}
	for len(pending) > 0 {
		count := len(pending)
		deferred := pending[:0]
		for _, m := range pending {
			ref := m.Before
			if m.After != "" {
				ref = m.After
			}
			pos := len(ids)
			if ref != "" {
				index := slices.Index(ids, ref)
				if index < 0 && seen[ref] {
					deferred = append(deferred, m)
					continue
				}
				if index >= 0 {
					pos = index
					if m.After != "" {
						pos++
					}
				}
			}
			ids = slices.Insert(ids, pos, m.Entry)
		}
		if len(deferred) == count {
			return nil, fmt.Errorf("菜单 %s 存在排序循环", id)
		}
		pending = deferred
	}
	return ids, nil
}

func (c *Catalog) RegisterExtension(owner string, contributions sdk.Contributions) (p.Release, error) {
	var group p.Group
	success := false
	defer func() {
		if !success {
			group.Close()
		}
	}()
	convert := func(raw sdk.MenuEntry) (Entry, error) {
		entry := Entry{ID: p.ID(raw.ID), Title: raw.Title, Icon: raw.Icon, When: raw.When, Dynamic: p.ID(raw.Dynamic), Action: p.Action{Command: p.ID(raw.Command), Args: raw.Args}}
		if entry.ID.Validate() != nil || entry.ID.Owner() != owner {
			return Entry{}, fmt.Errorf("扩展菜单 ID 无效 %s", raw.ID)
		}
		if _, err := p.Compile(raw.When); err != nil {
			return Entry{}, err
		}
		if entry.Dynamic != "" {
			if _, ok := c.Providers.Get(entry.Dynamic); !ok || entry.Dynamic.Owner() != owner || entry.Command != "" {
				return Entry{}, fmt.Errorf("菜单提供者无效 %s", entry.Dynamic)
			}
		} else {
			cmd, ok := c.Commands.Get(entry.Command)
			if !ok || entry.Command.Owner() != owner {
				return Entry{}, fmt.Errorf("扩展菜单命令无效 %s", entry.Command)
			}
			if cmd.Validate != nil {
				if err := cmd.Validate(entry.Args); err != nil {
					return Entry{}, err
				}
			}
		}
		return entry, nil
	}
	for _, provider := range contributions.MenuProviders {
		var items []Entry
		for _, raw := range provider.Items {
			if raw.Dynamic != "" {
				return nil, fmt.Errorf("动态菜单不能嵌套提供者")
			}
			item, err := convert(raw)
			if err != nil {
				return nil, err
			}
			items = append(items, item)
		}
		stop, err := c.Providers.Register(owner, p.ID(provider.ID), func(ctx context.Context, _ p.Invocation) ([]Entry, error) { return items, ctx.Err() })
		if err != nil {
			return nil, err
		}
		group.Add(stop)
	}
	for _, raw := range contributions.MenuEntries {
		entry, err := convert(raw)
		if err != nil {
			return nil, err
		}
		stop, err := c.Entries.Register(owner, entry.ID, entry)
		if err != nil {
			return nil, err
		}
		group.Add(stop)
	}
	for _, raw := range contributions.Menus {
		m := Mount{Menu: p.ID(raw.Menu), Entry: p.ID(raw.Entry), Before: p.ID(raw.Before), After: p.ID(raw.After), Slot: raw.Slot}
		if _, ok := c.Entries.Get(m.Entry); !ok || m.Entry.Owner() != owner || m.Menu.Validate() != nil {
			return nil, fmt.Errorf("无效菜单挂载 %s", raw.ID)
		}
		stop, err := c.Mounts.Register(owner, p.ID(raw.ID), m)
		if err != nil {
			return nil, err
		}
		group.Add(stop)
	}
	for _, m := range contributions.Menus {
		if _, err := c.Order(p.ID(m.Menu), Overrides{}); err != nil {
			return nil, err
		}
	}
	success = true
	return group.Close, nil
}
