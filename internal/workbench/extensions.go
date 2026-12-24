package workbench

import (
	"fmt"
	"io/fs"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	e "github.com/graphif/project-graph/internal/editor"
	"github.com/graphif/project-graph/internal/extension"
	p "github.com/graphif/project-graph/internal/platform"
	m "github.com/graphif/project-graph/internal/workbench/menus"
)

func (w *Window) reload() {
	for _, id := range w.Host.Installed() {
		manifest, _ := w.Host.Manifest(id)
		for i, b := range manifest.Contributes.Keybindings {
			w.Options.RenameBinding(p.ID(fmt.Sprintf("%s:key.%d", manifest.ID, i)), extension.BindingID(b))
		}
	}
	w.loaded.Update(func(n int) int { return n + 1 })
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
	if w.manager == nil {
		if err := w.UseExtensions(new(extension.Manager)); err != nil {
			return err
		}
	}
	return w.manager.Install(dir)
}
func (w *Window) UseExtensions(mgr *extension.Manager) error {
	w.DetachExtensions()
	stop, err := mgr.Attach(w.Host)
	if err != nil {
		return err
	}
	w.manager = mgr
	w.detach = stop
	return nil
}
func (w *Window) DetachExtensions() {
	if w.detach != nil {
		w.detach()
		w.detach = nil
		w.manager = nil
	}
}
func (w *Window) Disable() {
	if w.manager != nil {
		w.manager.Disable("")
	}
}
func (w *Window) extensionPanel(panel ui.Element) {
	panel.Label("扩展管理").Style(s.Width(480), s.MaxHeight(s.Percent(92)), panelMotion)
	heading("extension", "扩展管理")
	ui.DynamicOn(w.loaded.Get, func(_ int) {
		for _, id := range w.Host.Installed() {
			field("extension", w.Host.Name(id), func() { m.Button("停用扩展", "close", false, func() { w.manager.Disable(id.Owner()) }) })
		}
		for _, id := range w.Host.Panels.IDs() {
			spec, _ := w.Host.Panels.Get(id)
			heading("tree", spec.Title)
			values := map[string]*ui.Signal[string]{}
			ui.Form(func() {
				for _, control := range spec.Fields {
					value := ui.NewSignal(control.Value)
					values[control.ID] = value
					ui.Field(control.Label, func() {
						switch control.Type {
						case "select":
							ui.Select(value, control.Options).Label(control.Label)
						case "numberInput":
							numberField(control.Label, value, e.NumberRange{Min: -1e9, Max: 1e9, Step: 1})
						default:
							ui.TextInput(value).Label(control.Label).Style(s.Width(150))
						}
					})
				}
			})
			m.Primary("应用布局", "tree", func() {
				args := p.Args{}
				for key, sig := range values {
					args[key] = sig.Peek()
				}
				w.extensions.Set(false)
				w.Execute(p.Action{Command: p.ID(spec.Command), Args: args})
			})
		}
		ui.Divider()
		if w.Setup.Example != nil && len(w.Host.Installed()) == 0 {
			m.Button("安装思维导图示例", "tree", false, func() { w.report(w.Install(w.Setup.Example)) })
		}
		if w.Setup.Package != nil {
			loadPackage := func() {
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
			}
			if len(w.Host.Panels.IDs()) == 0 {
				ui.PrimaryButton("从目录加载扩展").OnClick(loadPackage)
			} else {
				m.Button("从目录加载扩展", "open", false, loadPackage)
			}
		}
	})
}
