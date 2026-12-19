package main

import (
	"flag"
	"log"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/graphif/project-graph/builtin/objects"
	"github.com/graphif/project-graph/builtin/presentation"
	"github.com/graphif/project-graph/internal/editor"
	"github.com/graphif/project-graph/internal/graph"
	"github.com/graphif/project-graph/internal/workbench"
)

var previewMode = flag.Bool("preview", false, "open the M0 drawing fixture")

func main() {
	flag.Parse()
	mygo.App.SetName("Project Graph")
	if *measure || *stress {
		if *measure && *stress {
			log.Fatal("choose either -m0 or -stress")
		}
		if *duration <= 0 || *rounds < 1 {
			log.Fatal("duration and rounds must be positive")
		}
		run := &experiment{}
		mygo.App.WhenReady(run.open)
		defer func() {
			if !run.finished {
				log.Fatal("M0 interrupted before all samples finished")
			}
		}()
	} else {
		mygo.App.WhenReady(openWindow)
	}
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}

func openWindow() {
	content := ui.View(editorView)
	if *previewMode {
		content = ui.View(newPreview().view)
	}
	mygo.NewWindow(mygo.WindowOptions{
		Title:          "Project Graph",
		Width:          1120,
		Height:         720,
		MinWidth:       760,
		MinHeight:      480,
		UseContentSize: true,
		Content:        content,
	})
}

func editorView() {
	c := new(editor.Catalog)
	stop, err := objects.Register(c)
	if err != nil {
		ui.Text(err.Error())
		return
	}
	ui.OnCleanup(stop)
	stop, err = presentation.Register(c)
	if err != nil {
		ui.Text(err.Error())
		return
	}
	ui.OnCleanup(stop)
	v := editor.New(c, graph.New(&c.Types))
	ui.OnCleanup(v.Close)
	if err := v.Bind(nil, 800*time.Millisecond); err != nil {
		ui.Text(err.Error())
		return
	}
	status := ui.NewSignal("双击创建节点 · 右拖连接 · 空格拖动画布 · F 适应画布")
	stage := workbench.NewStage(v, func(err error) { status.Set(err.Error()) })
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		stage.Show()
		ui.Divider()
		ui.Text(status).Style(s.Padding(8, 16), s.TextColor(s.Palette.TextMuted))
	})
}
