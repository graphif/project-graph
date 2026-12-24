package extension

import (
	"fmt"
	"io/fs"
	"slices"
	"sync"

	g "github.com/graphif/project-graph/internal/graph"
	p "github.com/graphif/project-graph/internal/platform"
)

func (pkg *Package) registerTypes(types *g.Types) (p.Release, error) {
	m := pkg.manifest
	defs := make([]g.Type, 0, len(m.Contributes.ObjectTypes))
	for _, item := range m.Contributes.ObjectTypes {
		caps := map[p.ID]bool{}
		for _, cap := range item.Capabilities {
			caps[p.ID(cap)] = true
		}
		defs = append(defs, g.Type{ID: p.ID(item.ID), Parent: p.ID(item.Parent), Version: item.Version, Schema: item.Schema, Renderer: p.ID(item.Renderer), Defaults: item.Defaults, Caps: caps})
	}
	if len(defs) == 0 {
		return func() {}, nil
	}
	return types.Register(m.ID, defs...)
}

type installed struct {
	pkg     *Package
	types   p.Release
	windows map[*Host]p.Release
}

// Window hosts share type identities. Each owns the handlers bound to its controls.
type Manager struct {
	hosts    []*Host
	packages []*installed
}

func (m *Manager) Attach(host *Host) (p.Release, error) {
	if slices.Contains(m.hosts, host) {
		return nil, fmt.Errorf("窗口已接入扩展管理")
	}
	if len(m.hosts) > 0 && m.hosts[0].Catalog.Types != host.Catalog.Types {
		return nil, fmt.Errorf("窗口类型注册表不一致")
	}
	for _, item := range m.packages {
		stop, err := host.attach(item.pkg)
		if err != nil {
			m.detach(host)
			return nil, err
		}
		item.windows[host] = stop
	}
	m.hosts = append(m.hosts, host)
	if len(m.packages) > 0 {
		host.changed()
	}
	return sync.OnceFunc(func() { m.detach(host) }), nil
}
func (m *Manager) detach(host *Host) {
	for _, item := range m.packages {
		if stop := item.windows[host]; stop != nil {
			stop()
			delete(item.windows, host)
		}
	}
	if i := slices.Index(m.hosts, host); i >= 0 {
		m.hosts = slices.Delete(m.hosts, i, i+1)
	}
	if len(m.hosts) == 0 {
		m.Disable("")
	}
}
func (m *Manager) Install(dir fs.FS) error {
	if len(m.hosts) == 0 {
		return fmt.Errorf("扩展管理器需要已连接的窗口")
	}
	pkg, err := readPackage(dir)
	if err != nil {
		return err
	}
	for _, part := range m.packages {
		if part.pkg.manifest.ID == pkg.manifest.ID {
			return fmt.Errorf("扩展 %s 已启用", pkg.manifest.Name)
		}
	}
	types, err := pkg.registerTypes(m.hosts[0].Catalog.Types)
	if err != nil {
		return err
	}
	item := &installed{pkg: pkg, types: types, windows: map[*Host]p.Release{}}
	for _, host := range m.hosts {
		stop, err := host.attach(pkg)
		if err != nil {
			item.release()
			return err
		}
		item.windows[host] = stop
	}
	m.packages = append(m.packages, item)
	for _, host := range m.hosts {
		host.changed()
	}
	return nil
}
func (i *installed) release() {
	for _, stop := range i.windows {
		stop()
	}
	i.types()
}
func (m *Manager) Disable(id string) {
	for i, item := range slices.Backward(m.packages) {
		if id == "" || item.pkg.manifest.ID == id {
			item.release()
			m.packages = slices.Delete(m.packages, i, i+1)
		}
	}
	for _, host := range m.hosts {
		host.changed()
	}
}
func (h *Host) Installed() []p.ID   { return h.extensions.IDs() }
func (h *Host) Name(id p.ID) string { manifest, _ := h.extensions.Get(id); return manifest.Name }
