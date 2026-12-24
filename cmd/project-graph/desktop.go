package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/graphif/project-graph/builtin/documentio"
	"github.com/graphif/project-graph/builtin/filesystem"
	"github.com/graphif/project-graph/builtin/objects"
	"github.com/graphif/project-graph/builtin/presentation"
	"github.com/graphif/project-graph/internal/base"
	e "github.com/graphif/project-graph/internal/editor"
	"github.com/graphif/project-graph/internal/extension"
	p "github.com/graphif/project-graph/internal/platform"
	d "github.com/graphif/project-graph/internal/platform/documents"
	r "github.com/graphif/project-graph/internal/platform/resources"
	w "github.com/graphif/project-graph/internal/workbench"
	m "github.com/graphif/project-graph/internal/workbench/menus"
	"github.com/graphif/project-graph/sdk/mindmap"
)

type desktop struct {
	extensions extension.Manager
	remote     *filesystem.Remote
	documents  *d.Service
	settings   base.URI
	dir        string
	options    w.Options
}

func newDesktop(dir string) (*desktop, error) {
	if dir == "" {
		root, err := os.UserConfigDir()
		if err != nil {
			return nil, err
		}
		dir = filepath.Join(root, "Project Graph")
	}
	store := new(r.Service)
	connections := map[string]filesystem.Connection{}
	connectionFile, err := os.Open(filepath.Join(dir, "connections.json"))
	if err == nil {
		defer connectionFile.Close()
		var list []filesystem.Connection
		if err = json.NewDecoder(io.LimitReader(connectionFile, 1<<20)).Decode(&list); err != nil {
			return nil, err
		}
		for _, c := range list {
			if c.ID == "" || connections[c.ID].ID != "" {
				return nil, errors.New("连接 ID 为空或重复")
			}
			connections[c.ID] = c
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	remote := &filesystem.Remote{Connections: connections}
	if _, err = remote.Register(store); err != nil {
		return nil, err
	}
	if _, err := filesystem.Register(store, filepath.Join(dir, "drafts")); err != nil {
		return nil, err
	}
	if _, err := store.Register("prg", "prg:fs.memory", r.Registration{Provider: new(filesystem.Memory), Scheme: "memory", Aliases: []string{"untitled"}}); err != nil {
		return nil, err
	}
	catalog := new(e.Catalog)
	if _, err := objects.RegisterWithText(catalog, w.MeasureText); err != nil {
		return nil, err
	}
	svc := &d.Service{Resources: store, Types: catalog.Types, Default: "prg:format.prg"}
	if _, err := svc.Formats.Register("prg", svc.Default, d.Codec{Name: "Project Graph", MediaType: documentio.MediaType, Extension: "prg", Format: documentio.PRG{}, ReadManifest: documentio.ReadManifest}); err != nil {
		return nil, err
	}
	uri, err := filesystem.URI(filepath.Join(dir, "settings.json"))
	if err != nil {
		return nil, err
	}
	app := &desktop{remote: remote, documents: svc, settings: uri, dir: dir, options: w.Options{Theme: "prg:theme.mocha", Policy: presentation.Screen, Grid: true, Keyboard: true, Timeout: 800}}
	file, _, err := store.Open(context.Background(), uri)
	if err == nil {
		defer file.Close()
		if err = json.NewDecoder(io.LimitReader(file, 2<<20)).Decode(&app.options); err != nil {
			return nil, err
		}
	} else if !errors.Is(err, r.ErrMissing) {
		return nil, err
	}
	return app, nil
}
func (a *desktop) persist(opts w.Options) error {
	data, err := json.MarshalIndent(opts, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(a.dir, 0700); err != nil {
		return err
	}
	if _, err = a.documents.Resources.Write(context.Background(), a.settings, bytes.NewReader(data), r.Options{ContentType: "application/json"}); err == nil {
		a.options = opts
	}
	return err
}
func (a *desktop) window() (*w.Window, p.Release, error) {
	var group p.Group
	c := &e.Catalog{Types: a.documents.Types}
	for _, register := range []func(*e.Catalog) (p.Release, error){objects.Register, presentation.Register} {
		stop, err := register(c)
		if err != nil {
			group.Close()
			return nil, nil, err
		}
		group.Add(stop)
	}
	space := &w.Workspace{Editor: c, Menus: &m.Catalog{Commands: &c.Commands}, Documents: a.documents, Options: a.options, Draft: func(id string) base.URI { u, _ := base.NewURI("draft", "", "/"+id+".prg"); return u }}
	win := w.NewWindow(space, w.Setup{LocalURI: filesystem.URI, NewRemote: a.remoteDialog, ManageRemote: a.manageRemote, NewWindow: a.open, Persist: a.persist, Example: mindmap.Files, Package: func(path string) (fs.FS, func() error, error) {
		root, err := os.OpenRoot(path)
		if err != nil {
			return nil, nil, err
		}
		return root.FS(), root.Close, nil
	}})
	stop, err := presentation.RegisterWorkbench(win)
	if err != nil {
		group.Close()
		return nil, nil, err
	}
	group.Add(stop)
	if err := win.UseExtensions(&a.extensions); err != nil {
		group.Close()
		return nil, nil, err
	}
	group.Add(win.DetachExtensions)
	return win, group.Close, nil
}
func (a *desktop) open() {
	win, release, err := a.window()
	if err != nil {
		mygo.Dialog.Error("启动失败", err.Error())
		return
	}
	native := mygo.NewWindow(mygo.WindowOptions{
		Title: "Project Graph", Width: 1180, Height: 780, MinWidth: 760, MinHeight: 520,
		UseContentSize: true, TitleBarStyle: mygo.TitleBarHiddenInset, TitleBarHeight: 44,
		Vibrancy: mygo.VibrancyTabbed, Content: ui.View(win.Show),
	})
	win.BindNative(native)
	native.OnClosed(release)
}
