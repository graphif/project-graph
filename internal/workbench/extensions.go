package workbench

import (
	"io/fs"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	p "github.com/graphif/project-graph/internal/platform"
	m "github.com/graphif/project-graph/internal/workbench/menus"
)

func (w *Window) reload() {
	w.cancelMenu()
	for _, tab := range w.Tabs {
		for _, stage := range tab.Stages {
			stage.View.Cancel()
			stage.View.Pipeline.Release()
			w.report(w.apply(stage))
			stage.Canvas.Repaint()
		}
	}
	w.barState = ""
	w.refresh()
}
func (w *Window) Install(dir fs.FS) error {
	stop, err := w.Host.Install(dir)
	if err != nil {
		return err
	}
	w.unload = stop
	w.loaded.Set(true)
	return nil
}
func (w *Window) Disable() {
	if w.unload != nil {
		w.unload()
		w.unload = nil
		w.loaded.Set(false)
	}
}
func (w *Window) extensionPanel(panel ui.Element) {
	panel.Label("扩展管理").Style(s.Width(480))
	heading("extension", "扩展管理")
	ui.Show(w.loaded, func() {
		for _, id := range w.Host.Panels.IDs() {
			spec, _ := w.Host.Panels.Get(id)
			heading("tree", spec.Title)
			values := map[string]*ui.Signal[string]{}
			for _, control := range spec.Fields {
				value := ui.NewSignal(control.Value)
				values[control.ID] = value
				field("pencil", control.Label, func() {
					if control.Type == "select" {
						ui.Select(value, control.Options).Label(control.Label)
					} else {
						ui.TextInput(value).Label(control.Label).Style(s.Width(150))
					}
				})
			}
			m.Button("应用布局", "tree", false, func() {
				args := p.Args{}
				for key, sig := range values {
					args[key] = sig.Peek()
				}
				w.extensions.Set(false)
				w.Execute(p.Action{Command: p.ID(spec.Command), Args: args})
			})
		}
		ui.Divider()
		m.Button("停用扩展", "close", false, w.Disable)
	}, func() {
		if w.Setup.Example != nil {
			m.Button("安装思维导图示例", "tree", false, func() { w.report(w.Install(w.Setup.Example)) })
		}
		if w.Setup.Package != nil {
			m.Button("从目录加载扩展", "open", false, func() {
				go func() {
					dirs, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: w.Native, Title: "选择含 manifest.json 的目录", Directory: true})
					if err != nil {
						w.Context.Post(func() { w.report(err) })
						return
					}
					if len(dirs) == 0 {
						return
					}
					dir, close, err := w.Setup.Package(dirs[0])
					w.Context.Post(func() {
						if err != nil {
							w.report(err)
							return
						}
						defer close()
						w.report(w.Install(dir))
					})
				}()
			})
		}
	})
}
