package menus

import (
	"fmt"
	"math"
	"slices"
	"strings"

	p "github.com/graphif/project-graph/internal/platform"
)

func (c *Catalog) validateEntry(key p.ID, item Entry, opts Overrides) error {
	if key != item.ID || key.Validate() != nil {
		return fmt.Errorf("入口 ID 无效 %s", key)
	}
	kinds := 0
	for _, id := range []p.ID{item.Command, item.Submenu, item.Dynamic, item.Ref} {
		if id != "" {
			if err := id.Validate(); err != nil {
				return err
			}
			kinds++
		}
	}
	if item.Separator {
		kinds++
	}
	if kinds != 1 {
		return fmt.Errorf("%s 需要且只能选择一种菜单功能", key)
	}
	if item.Layout != "" && (item.Submenu == "" && item.Dynamic == "" || item.Layout != "row" && item.Layout != "grid" || item.Columns < 0 || item.Columns > 10) {
		return fmt.Errorf("%s 的分组布局或列数无效", key)
	}
	if item.Ref != "" {
		shared, ok := opts.Entries[item.Ref]
		if !ok || shared.Ref != "" {
			return fmt.Errorf("共享入口无效或循环引用 %s", key)
		}
	}
	if !slices.Contains([]string{"", "selection", "hit", "resource"}, item.Target) {
		return fmt.Errorf("%s 的操作目标无效", key)
	}
	if _, err := p.Compile(item.When); err != nil {
		return fmt.Errorf("%s 的显示条件无效: %w", key, err)
	}
	if cmd, ok := c.Commands.Get(item.Command); ok {
		if cmd.Run == nil && len(cmd.Macro) == 0 {
			return fmt.Errorf("%s 只支持按住执行", cmd.Title)
		}
		if cmd.Validate != nil {
			if err := cmd.Validate(item.Args); err != nil {
				return fmt.Errorf("%s 的参数无效: %w", cmd.Title, err)
			}
		}
	}
	return nil
}

// Validate walks the complete layout even for hidden or conditional branches.
// No providers run while editing or loading preferences.
func (c *Catalog) Validate(opts Overrides) error {
	for id := range opts.Hidden {
		if err := id.Validate(); err != nil {
			return err
		}
	}
	for id, removed := range opts.Removed {
		if err := id.Validate(); err != nil {
			return err
		}
		for key := range removed {
			if err := key.Validate(); err != nil {
				return err
			}
		}
	}
	for key, item := range opts.Entries {
		if err := c.validateEntry(key, item, opts); err != nil {
			return err
		}
	}
	for id, entries := range opts.Local {
		if err := id.Validate(); err != nil {
			return err
		}
		for key, item := range entries {
			if err := c.validateEntry(key, item, opts); err != nil {
				return err
			}
		}
	}
	visited, stack := map[p.ID]bool{}, map[p.ID]bool{}
	triggers := map[string]string{}
	var walk func(p.ID) error
	walk = func(id p.ID) error {
		if stack[id] {
			return fmt.Errorf("子菜单循环 %s", id)
		}
		if visited[id] {
			return nil
		}
		if err := id.Validate(); err != nil {
			return err
		}
		def, ok := c.Definition(id, opts)
		if !ok {
			if id.Owner() == "user" {
				return fmt.Errorf("找不到菜单 %s", id)
			}
			return nil
		}
		if def.Surface != Bar && def.Surface != Popup && def.Surface != Pie {
			return fmt.Errorf("菜单类型无效 %s", id)
		}
		if _, err := p.Compile(def.When); err != nil {
			return fmt.Errorf("%s 的启用条件无效: %w", def.Title, err)
		}
		ids, err := c.Order(id, opts)
		if err != nil {
			return err
		}
		if def.Surface == Pie {
			if len(ids) == 0 || len(ids) > 32 {
				return fmt.Errorf("饼盘需要 1 至 32 个槽位")
			}
			if def.DeadZone < 0 || def.DeadZone >= def.PieRadius() || def.Radius < 0 || def.Radius > 500 || math.Abs(def.Angle) > 360 {
				return fmt.Errorf("请检查饼盘 %s 的半径、死区和起始方向", def.Title)
			}
			if strings.TrimSpace(def.Title) == "" && id.Owner() == "user" {
				return fmt.Errorf("请输入饼盘名称")
			}
			if def.Trigger != "" && !def.Nested && !def.Disabled {
				if _, err := p.NewKeys([]p.Binding{{Key: def.Trigger, Continuous: true}}, 0); err != nil {
					return fmt.Errorf("%s 的触发键无效: %w", def.Title, err)
				}
				key := p.NormalizeKey(strings.TrimSpace(def.Trigger))
				if other, used := triggers[key]; used {
					return fmt.Errorf("饼盘「%s」与「%s」的触发键 %s 重复", def.Title, other, key)
				}
				triggers[key] = def.Title
			}
		}
		stack[id] = true
		defer delete(stack, id)
		seen := map[p.ID]bool{}
		for _, key := range ids {
			if key == "" {
				continue
			}
			if err := key.Validate(); err != nil {
				return err
			}
			if seen[key] {
				return fmt.Errorf("菜单 %s 中有重复的入口 %s", id, key)
			}
			seen[key] = true
			entry, exists := c.Entry(id, key, opts)
			if !exists {
				if key.Owner() == "user" {
					return fmt.Errorf("找不到菜单入口 %s", key)
				}
				// An unloaded contribution retains its location.
				continue
			}
			if def.Surface == Pie && (entry.Separator || entry.Dynamic != "") {
				return fmt.Errorf("饼盘的每个槽位只能放置一个命令或子盘")
			}
			if entry.Submenu != "" {
				child, ok := c.Definition(entry.Submenu, opts)
				if !ok && entry.Submenu.Owner() == "user" {
					return fmt.Errorf("找不到子菜单 %s", entry.Submenu)
				}
				if ok && (def.Surface == Pie) != (child.Surface == Pie) {
					return fmt.Errorf("饼盘和普通菜单不能互相嵌套")
				}
				if err := walk(entry.Submenu); err != nil {
					return err
				}
			}
		}
		visited[id] = true
		return nil
	}
	for _, id := range c.Menus.IDs() {
		if err := walk(id); err != nil {
			return err
		}
	}
	for id := range opts.Definitions {
		if err := walk(id); err != nil {
			return err
		}
	}
	for id := range opts.Items {
		if err := walk(id); err != nil {
			return err
		}
	}
	return nil
}
