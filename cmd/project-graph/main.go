package main

import (
	"flag"
	"log"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

var previewMode = flag.Bool("preview", false, "open the M0 drawing fixture")

func main() {
	flag.Parse()
	mygo.App.SetName("Project Graph")
	if *measure || *stress || *regression {
		if *measure && *stress || *regression && (*measure || *stress) {
			log.Fatal("choose one of -m0, -stress, -m9")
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
	if !*previewMode {
		app, err := newDesktop("")
		if err != nil {
			mygo.Dialog.Error("启动失败", err.Error())
			return
		}
		app.open()
		return
	}
	mygo.NewWindow(mygo.WindowOptions{
		Title:          "Project Graph",
		Width:          1120,
		Height:         720,
		MinWidth:       760,
		MinHeight:      480,
		UseContentSize: true,
		Content:        ui.View(newPreview().view),
	})
}
