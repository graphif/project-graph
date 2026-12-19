package workbench

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/graphif/project-graph/internal/base"
	p "github.com/graphif/project-graph/internal/platform"
	d "github.com/graphif/project-graph/internal/platform/documents"
	r "github.com/graphif/project-graph/internal/platform/resources"
)

func (w *Window) observe(tab *Tab) p.Release {
	ctx := w.Context
	if ctx == nil {
		return nil
	}
	doc := tab.Handle.Document
	updates, stop := doc.Subscribe()
	go func() {
		for range updates {
			ctx.Post(func() {
				if !slices.Contains(w.Tabs, tab) {
					return
				}
				binding := tab.Handle.Binding()
				rebound := binding.Key != tab.bound.Key
				if rebound {
					tab.Draft = false
					tab.bound = binding
				}
				for _, st := range tab.Stages {
					if rebound {
						st.View.ReadOnly = false
						st.View.Scope.Values["prg:resource.scheme"] = binding.URI.Scheme()
						st.View.Scope.Capabilities["prg:document.save"] = true
					}
					if st.View.Scene.Revision() != doc.Revision() {
						st.View.Update()
						if w.Current == tab {
							st.Canvas.Repaint()
						}
					}
				}
				if w.Current != tab {
					w.list.Update(func(n int) int { return n + 1 })
				}
				w.refresh()
			})
		}
	}()
	return stop
}

func (w *Window) Open(uri base.URI) {
	go func() {
		var err error
		if uri.Scheme() == "" {
			paths, e := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: w.Native, Title: "打开工程", Filters: []mygo.FileFilter{{Name: "Project Graph", Extensions: []string{"prg"}}}})
			if e != nil {
				w.Context.Post(func() { w.report(e) })
				return
			}
			if len(paths) == 0 {
				return
			}
			uri, err = w.Setup.LocalURI(paths[0])
			if err != nil {
				w.Context.Post(func() { w.report(err) })
				return
			}
		}
		h, err := w.Documents.Open(context.Background(), uri)
		w.Context.Post(func() {
			if err != nil {
				w.report(err)
				return
			}
			if err = w.Add(context.Background(), h, false); err != nil {
				w.report(err)
				return
			}
			if id, ok := strings.CutPrefix(uri.Fragment(), "node="); ok {
				v := w.Current.Stage().View
				v.Select(id)
				v.Camera.Fit(v.Scene.Bounds(id), 280*time.Millisecond, time.Now())
				w.Current.Stage().Canvas.Repaint()
			}
		})
	}()
}
func (w *Window) Save(tab *Tab, as bool, uri base.URI, after func()) {
	if tab == nil {
		return
	}
	if err := tab.Stage().Finish(); err != nil {
		w.report(err)
		return
	}
	choose := as && uri.Scheme() == ""
	w.status.Set("正在保存…")
	go func() {
		var err error
		if choose {
			var name string
			name, err = mygo.Dialog.Save(mygo.SaveDialogOptions{Parent: w.Native, DefaultPath: "项目.prg", Filters: []mygo.FileFilter{{Name: "Project Graph", Extensions: []string{"prg"}}}})
			if err == nil && name == "" {
				w.Context.Post(w.refresh)
				return
			}
			if err == nil {
				uri, err = w.Setup.LocalURI(name)
			}
		}
		if err == nil {
			if as {
				err = tab.Handle.SaveAs(context.Background(), uri, w.Documents.Default, choose)
			} else {
				err = tab.Handle.Save(context.Background())
			}
		}
		w.Context.Post(func() {
			if err == nil && as {
				tab.Draft = false
				for _, stage := range tab.Stages {
					stage.View.ReadOnly = false
					stage.View.Scope.Values["prg:resource.scheme"] = uri.Scheme()
					stage.View.Scope.Capabilities["prg:document.save"] = true
				}
			}
			w.report(err)
			w.refresh()
			if err == nil && after != nil {
				after()
			}
		})
	}()
}
func (w *Window) schedule() {
	if w.Draft == nil {
		return
	}
	w.timer = time.AfterFunc(20*time.Second, func() {
		w.Context.Post(func() {
			var jobs []*d.Handle
			for _, tab := range w.Tabs {
				if tab.Handle.Document.Dirty() {
					jobs = append(jobs, tab.Handle)
				}
			}
			go func() {
				for _, h := range jobs {
					target := w.Draft("recovery-" + h.Document.ID())
					if err := h.Recovery(context.Background(), target); err != nil {
						w.Context.Post(func() { w.report(fmt.Errorf("恢复副本写入失败: %w", err)) })
					}
				}
				w.Context.Post(w.schedule)
			}()
		})
	})
}
func (w *Window) Drafts(ctx context.Context) ([]r.Info, error) {
	if w.Draft == nil {
		return nil, nil
	}
	resource, err := w.Documents.Resources.Lookup(w.Draft("list"))
	if err != nil {
		return nil, err
	}
	if resource.List == nil {
		return nil, nil
	}
	return resource.List(ctx, resource.URI)
}
