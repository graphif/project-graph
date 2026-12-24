package workbench

import (
	"bytes"
	"fmt"

	"github.com/egoist/mygo"
	r "github.com/graphif/project-graph/internal/platform/resources"
	m "github.com/graphif/project-graph/internal/workbench/menus"
)

func menuFilters() []mygo.FileFilter {
	return []mygo.FileFilter{{Name: "Project Graph 菜单配置", Extensions: []string{"json"}}}
}

func (w *Window) exportMenus(options m.Overrides) {
	data, err := w.Menus.Export(options)
	if err != nil {
		w.report(err)
		return
	}
	if w.Setup.LocalURI == nil {
		w.report(fmt.Errorf("无法访问本地文件"))
		return
	}
	ctx := w.Context
	go func() {
		path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{Parent: w.Native, Title: "导出所有菜单配置", DefaultPath: "Project Graph 菜单.json", Filters: menuFilters()})
		if err == nil && path != "" {
			var uri r.URI
			uri, err = w.Setup.LocalURI(path)
			if err == nil {
				_, err = w.Documents.Resources.Write(w.lifetime, uri, bytes.NewReader(data), r.Options{ContentType: "application/json"})
			}
		}
		if err != nil {
			ctx.Post(func() { w.report(err) })
		}
	}()
}
func (w *Window) loadMenus(path string) (m.Overrides, error) {
	uri, err := w.Setup.LocalURI(path)
	if err != nil {
		return m.Overrides{}, err
	}
	reader, _, err := w.Documents.Resources.Open(w.lifetime, uri)
	if err != nil {
		return m.Overrides{}, err
	}
	defer reader.Close()
	return m.ReadFile(reader)
}
func (w *Window) importMenus(layout *m.Layout, refresh func()) {
	if w.Setup.LocalURI == nil {
		w.report(fmt.Errorf("无法访问本地文件"))
		return
	}
	ctx := w.Context
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: w.Native, Title: "导入菜单栏、右键菜单和饼盘", Filters: menuFilters()})
		var options m.Overrides
		if err == nil {
			if len(paths) == 0 {
				return
			}
			options, err = w.loadMenus(paths[0])
		}
		ctx.Post(func() {
			if !w.settings.Peek() {
				return
			}
			if err == nil {
				if w.Setup.MigrateMenus != nil {
					w.Setup.MigrateMenus(&options)
				}
				err = w.Menus.Validate(options)
			}
			if err != nil {
				w.report(err)
				return
			}
			*layout.Options = options
			w.Menus.Edit(layout.Options)
			refresh()
		})
	}()
}
