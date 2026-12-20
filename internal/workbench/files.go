package workbench

import (
	"context"
	"errors"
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

type fileJob struct {
	label  string
	ctx    context.Context
	cancel context.CancelFunc
}

func (w *Window) beginFile(label string) *fileJob {
	ctx, cancel := context.WithCancel(w.lifetime)
	job := &fileJob{label, ctx, cancel}
	w.jobs = append(w.jobs, job)
	w.jobVersion.Update(func(n int) int { return n + 1 })
	return job
}
func (w *Window) finishFile(job *fileJob, err error) {
	job.cancel()
	if i := slices.Index(w.jobs, job); i >= 0 {
		w.jobs = slices.Delete(w.jobs, i, i+1)
		w.jobVersion.Update(func(n int) int { return n + 1 })
	}
	if !errors.Is(err, context.Canceled) {
		w.report(err)
	}
}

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

func (w *Window) filters() ([]mygo.FileFilter, string) {
	var filters []mygo.FileFilter
	var ext string
	for _, id := range w.Documents.Formats.IDs() {
		codec, ok := w.Documents.Formats.Get(id)
		if !ok || codec.Extension == "" {
			continue
		}
		filters = append(filters, mygo.FileFilter{Name: codec.Name, Extensions: []string{codec.Extension}})
		if id == w.Documents.Default {
			ext = "." + codec.Extension
		}
	}
	return filters, ext
}
func (w *Window) Open(uri base.URI) {
	w.openFile(uri, false)
}
func (w *Window) openFile(uri base.URI, draft bool) {
	filters, _ := w.filters()
	if uri.Scheme() == "" && w.Setup.LocalURI == nil {
		w.report(fmt.Errorf("请选择已注册的资源地址"))
		return
	}
	job := w.beginFile("打开")
	go func() {
		var err error
		if uri.Scheme() == "" {
			paths, e := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: w.Native, Title: "打开工程", Filters: filters})
			if e != nil || len(paths) == 0 {
				w.Context.Post(func() { w.finishFile(job, e) })
				return
			}
			uri, err = w.Setup.LocalURI(paths[0])
			if err != nil {
				w.Context.Post(func() { w.finishFile(job, err) })
				return
			}
		}
		h, err := w.Documents.Open(job.ctx, uri)
		// A window can close after Open succeeds but before its UI callback runs.
		var abandon func() bool
		if err == nil {
			abandon = context.AfterFunc(job.ctx, func() { h.Close(true) })
		}
		w.Context.Post(func() {
			defer func() { w.finishFile(job, err) }()
			if err != nil {
				return
			}
			if !abandon() {
				return
			}
			if err = job.ctx.Err(); err != nil {
				h.Close(true)
				return
			}
			if err = w.Add(job.ctx, h, draft); err != nil {
				return
			}
			if draft && w.Current.Draft {
				w.Current.Name = "恢复副本 · " + h.Binding().Title
				w.refresh()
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
	w.writeFile(tab, as, false, uri, after)
}
func (w *Window) Export(tab *Tab, uri base.URI, after func()) {
	w.writeFile(tab, true, true, uri, after)
}
func (w *Window) writeFile(tab *Tab, as, export bool, uri base.URI, after func()) {
	if tab == nil {
		return
	}
	if err := tab.Stage().Finish(); err != nil {
		w.report(err)
		return
	}
	choose := as && uri.Scheme() == ""
	if choose && w.Setup.LocalURI == nil {
		w.report(fmt.Errorf("请选择已注册的资源地址"))
		return
	}
	filters, ext := w.filters()
	title := "另存为"
	if export {
		title = "导出副本"
	}
	label := "保存"
	if export {
		label = "导出"
	}
	job := w.beginFile(label)
	go func() {
		var err error
		if choose {
			var name string
			name, err = mygo.Dialog.Save(mygo.SaveDialogOptions{Parent: w.Native, Title: title, DefaultPath: "项目" + ext, Filters: filters})
			if err == nil && name == "" {
				w.Context.Post(func() { w.finishFile(job, nil) })
				return
			}
			if err == nil {
				uri, err = w.Setup.LocalURI(name)
			}
		}
		if err == nil {
			if export {
				err = tab.Handle.Export(job.ctx, uri, w.Documents.FormatFor(uri), choose)
			} else if as {
				err = tab.Handle.SaveAs(job.ctx, uri, w.Documents.FormatFor(uri), choose)
			} else {
				err = tab.Handle.Save(job.ctx)
			}
		}
		w.Context.Post(func() {
			w.finishFile(job, err)
			if !slices.Contains(w.Tabs, tab) {
				return
			}
			if err == nil && as && !export {
				tab.Draft = false
				for _, stage := range tab.Stages {
					stage.View.ReadOnly = false
					stage.View.Scope.Values["prg:resource.scheme"] = uri.Scheme()
					stage.View.Scope.Capabilities["prg:document.save"] = true
				}
			}
			w.refresh()
			if err == nil && after != nil {
				after()
			}
		})
	}()
}
func (w *Window) schedule() {
	if w.Draft == nil || w.lifetime.Err() != nil {
		return
	}
	delay := w.Options.RecoverySeconds
	if delay <= 0 {
		delay = 20
	}
	w.timer = time.AfterFunc(time.Duration(delay)*time.Second, func() {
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
					if err := h.Recovery(w.lifetime, target); err != nil && w.lifetime.Err() == nil {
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
