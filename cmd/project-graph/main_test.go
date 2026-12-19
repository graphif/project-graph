package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/apptest"
	"github.com/egoist/mygo/ui"
	p "github.com/graphif/project-graph/internal/platform"
	w "github.com/graphif/project-graph/internal/workbench"
)

func TestMain(m *testing.M) {
	os.Exit(apptest.Run(m))
}

func TestNativeWindow(t *testing.T) {
	apptest.Reset()
	openWindow()
	windows := mygo.Windows()
	if len(windows) != 1 {
		t.Fatalf("got %d windows, want one", len(windows))
	}
	defer windows[0].Close()
	if windows[0].Page() != nil {
		t.Fatal("expected a native UI window")
	}
}

func TestNativeFilePickers(t *testing.T) {
	apptest.Reset()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	dir := t.TempDir()
	app, err := newDesktop(dir)
	check(err)
	win, release, err := app.window()
	check(err)
	defer release()
	tt := ui.NewTester(win.Show, 1000, 640)
	defer tt.Close()
	tt.SetReduceMotion(true)
	parent := mygo.NewWindow(mygo.WindowOptions{Title: "graph", Width: 1000, Height: 640, Content: ui.View(func() {})})
	defer parent.Close()
	win.BindNative(parent)
	check(win.PickRemote(w.RemoteOpen))
	children := apptest.Windows()
	if len(children) != 2 {
		t.Fatal("remote picker window", len(children))
	}
	closed := make(chan struct{})
	for _, child := range children {
		if child == parent {
			continue
		}
		if child.Page() != nil {
			t.Fatal("remote picker needs native controls")
		}
		child.OnClosed(func() { close(closed) })
		child.Close()
	}
	select {
	case <-closed:
	case <-time.After(time.Second):
		t.Fatal("missing remote close notification", len(mygo.Windows()), len(apptest.Windows()))
	}
	if len(mygo.Windows()) != 1 || len(apptest.Dialogs()) != 0 {
		t.Fatal("remote close", len(mygo.Windows()), len(apptest.Windows()), apptest.Dialogs())
	}
	wait := func(done func() bool) {
		t.Helper()
		limit := time.Now().Add(5 * time.Second)
		for !done() {
			tt.Frame()
			if time.Now().After(limit) {
				t.Fatal(tt.Texts(), apptest.Dialogs())
			}
		}
	}
	file := filepath.Join(dir, "本地示例.prg")
	win.Execute(p.Action{Command: "prg:object.create", Args: p.Args{"text": "本地文件"}})
	first := win.Current
	apptest.AnswerSave(file)
	win.Execute(p.Action{Command: "prg:file.save-as"})
	wait(func() bool { return !first.Draft })
	check(win.New(t.Context()))
	check(win.Close(first, false))
	apptest.AnswerOpen([]string{file})
	win.Execute(p.Action{Command: "prg:file.open"})
	wait(func() bool { return len(win.Tabs) == 2 })
	if win.Current.Handle.Document.Len() != 1 || len(apptest.Dialogs()) != 2 {
		t.Fatal("local picker", apptest.Dialogs())
	}
}
