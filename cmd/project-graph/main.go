package main

import (
	"log"

	"github.com/egoist/mygo"
)

func main() {
	mygo.App.SetName("Project Graph")
	mygo.App.WhenReady(openWindow)
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}

func openWindow() {
	app, err := newDesktop("")
	if err != nil {
		mygo.Dialog.Error("启动失败", err.Error())
		return
	}
	app.open()
}
