package main

import (
	"os"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/apptest"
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
