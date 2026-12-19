package main

import (
	"log"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func main() {
	mygo.App.SetName("Project Graph")
	mygo.App.WhenReady(openWindow)
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}

func openWindow() {
	mygo.NewWindow(mygo.WindowOptions{
		Title:          "Project Graph",
		Width:          1120,
		Height:         720,
		MinWidth:       760,
		MinHeight:      480,
		UseContentSize: true,
		Content:        ui.View(view),
	})
}

func view() {
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
		ui.Text("Project Graph").Style(s.FontSize(24), s.FontWeight(s.Semibold))
	})
}
