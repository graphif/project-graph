package presentation

import (
	"fmt"
	"strings"

	p "github.com/graphif/project-graph/internal/platform"
	w "github.com/graphif/project-graph/internal/workbench"
	m "github.com/graphif/project-graph/internal/workbench/menus"
)

// These mappings describe the previous release, independent of registration order.
func migrateContributionIDs(win *w.Window) {
	opt := &win.Options
	for oldID, newID := range map[p.ID]p.ID{
		"prg:key.0":  "prg:key.text.toggle-width",
		"prg:key.1":  "prg:key.camera.move-up",
		"prg:key.2":  "prg:key.tree.direction-up",
		"prg:key.3":  "prg:key.section.group",
		"prg:key.4":  "prg:key.section.ungroup",
		"prg:key.5":  "prg:key.layout.align-bottom",
		"prg:key.6":  "prg:key.edge.endpoint-down",
		"prg:key.7":  "prg:key.tree.layout-down",
		"prg:key.8":  "prg:key.edge.endpoint-up",
		"prg:key.9":  "prg:key.edge.endpoint-left",
		"prg:key.10": "prg:key.edge.endpoint-right",
		"prg:key.11": "prg:key.edge.endpoint-auto",
		"prg:key.12": "prg:key.editor.undo",
		"prg:key.13": "prg:key.editor.redo",
		"prg:key.14": "prg:key.editor.redo.alternate",
		"prg:key.15": "prg:key.editor.select-all",
		"prg:key.16": "prg:key.graph.node.edit",
		"prg:key.17": "prg:key.editor.delete-selection",
		"prg:key.18": "prg:key.camera.fit-selection",
		"prg:key.19": "prg:key.layout.align-top",
		"prg:key.20": "prg:key.layout.align-left",
		"prg:key.21": "prg:key.layout.align-right",
		"prg:key.22": "prg:key.layout.align-horizontal",
		"prg:key.23": "prg:key.layout.align-vertical",
	} {
		opt.RenameBinding(oldID, newID)
	}
	// Other built-in bindings used the action ID itself.
	for _, id := range win.Editor.Bindings.IDs() {
		if strings.HasPrefix(string(id), "prg:key.") {
			opt.RenameBinding(p.ID(strings.Replace(string(id), "prg:key.", "prg:", 1)), id)
		}
	}
	gestures := map[p.ID]p.ID{
		"prg:gesture.0": "prg:gesture.create-text",
		"prg:gesture.1": "prg:gesture.create-point",
		"prg:gesture.2": "prg:gesture.connect-line",
		"prg:gesture.3": "prg:gesture.connect-spline",
		"prg:gesture.4": "prg:gesture.connect-new-text",
		"prg:gesture.5": "prg:gesture.connect-arc",
		"prg:gesture.6": "prg:gesture.create-child",
	}
	for i, rule := range opt.Rules {
		if id, ok := gestures[rule.Base]; ok {
			opt.Rules[i].Base = id
		}
	}
	win.Setup.MigrateMenus = migrateCorners
	migrateCorners(&opt.Menus)
}

func migrateCorners(opt *m.Overrides) {
	for _, menu := range []string{"prg:menu.context-source-port", "prg:menu.context-target-port"} {
		for i, side := range []string{"top-left", "top-right", "bottom-left", "bottom-right"} {
			old := p.ID(fmt.Sprintf("%s.corner-%d", menu, i))
			id := p.ID(menu + ".corner-" + side)
			opt.RenameEntry(old, id)
		}
	}
}
