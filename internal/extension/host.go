package extension

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	e "github.com/graphif/project-graph/internal/editor"
	g "github.com/graphif/project-graph/internal/graph"
	p "github.com/graphif/project-graph/internal/platform"
	r "github.com/graphif/project-graph/internal/render"
	"github.com/graphif/project-graph/sdk"
)

type Host struct {
	Catalog       *e.Catalog
	Panels        p.Registry[sdk.Panel]
	extensions    p.Registry[sdk.Manifest]
	Changed       func()
	RegisterMenus func(string, sdk.Contributions) (p.Release, error)
}

func (h *Host) Manifest(id p.ID) (sdk.Manifest, bool) { return h.extensions.Get(id) }

type Package struct {
	manifest sdk.Manifest
	code     []byte
}

func readPackage(dir fs.FS) (*Package, error) {
	data, err := fs.ReadFile(dir, "manifest.json")
	if err != nil {
		return nil, err
	}
	var m sdk.Manifest
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, err
	}
	if !fs.ValidPath(m.Entry) || m.Engine != "^1.0.0" || m.Version == "" || m.ID == "prg" || m.ID == "user" || p.ID(m.ID+":extension").Validate() != nil {
		return nil, fmt.Errorf("扩展清单、版本或命名空间无效")
	}
	for _, permission := range m.Permissions {
		if permission != "graph.layout" {
			return nil, fmt.Errorf("未授权的扩展能力 %s", permission)
		}
	}
	code, err := fs.ReadFile(dir, m.Entry)
	if err != nil {
		return nil, err
	}
	if strings.HasSuffix(m.Entry, ".hex") {
		code, err = hex.DecodeString(strings.TrimSpace(string(code)))
		if err != nil {
			return nil, err
		}
	}
	if len(code) < 8 || string(code[:4]) != "\x00asm" || len(code) > 8<<20 {
		return nil, fmt.Errorf("无效 WebAssembly 模块")
	}
	return &Package{manifest: m, code: code}, nil
}
func (h *Host) Install(dir fs.FS) (p.Release, error) {
	pkg, err := readPackage(dir)
	if err != nil {
		return nil, err
	}
	stop, err := pkg.registerTypes(h.Catalog.Types)
	if err != nil {
		return nil, err
	}
	release, err := h.attach(pkg)
	if err != nil {
		stop()
		return nil, err
	}
	h.changed()
	return sync.OnceFunc(func() { release(); stop(); h.changed() }), nil
}
func (h *Host) changed() {
	if h.Changed != nil {
		h.Changed()
	}
}

// Older manifests omit IDs. Name their bindings by command and the portable
// key sequence, keeping the name independent of the OS and manifest order.
func BindingID(binding sdk.Binding) p.ID {
	if binding.ID != "" {
		return p.ID(binding.ID)
	}
	name := p.KeybindingID(p.ID(binding.Command))
	for _, step := range strings.Fields(strings.ToLower(binding.Key)) {
		name += ".key-" + p.ID(keyNames.Replace(step))
	}
	// One command may reuse a shortcut in mutually exclusive contexts.
	if condition := strings.TrimSpace(binding.When); condition != "" {
		sum := sha256.Sum256([]byte(condition))
		name += p.ID(fmt.Sprintf(".when-%x", sum[:8]))
	}
	return name
}

var keyNames = strings.NewReplacer(
	"+", "-", "-", "minus", "=", "equals", ",", "comma", ".", "period",
	"/", "slash", ";", "semicolon", "'", "quote", "[", "bracket-left",
	"]", "bracket-right", "\\", "backslash", "`", "backquote", "·", "backquote",
)

func (h *Host) attach(pkg *Package) (p.Release, error) {
	m := pkg.manifest
	runtime := NewRuntime(pkg.code)
	group := p.Group{runtime.Close}
	ok := false
	defer func() {
		if !ok {
			group.Close()
		}
	}()
	stop, err := h.extensions.Register(m.ID, p.ID(m.ID+":extension"), m)
	if err != nil {
		return nil, err
	}
	group.Add(stop)
	c := h.Catalog
	for _, preset := range m.Contributes.Presets {
		if _, ok := c.Types.Resolve(p.ID(preset.Type)); !ok {
			return nil, fmt.Errorf("预设类型缺失 %s", preset.Type)
		}
		stop, err := c.Presets.Register(m.ID, p.ID(preset.ID), e.Preset{Title: preset.Title, Type: p.ID(preset.Type), Edit: preset.Edit, Relation: preset.Relation, Properties: preset.Properties})
		if err != nil {
			return nil, err
		}
		group.Add(stop)
		if preset.Relation {
			continue
		}
		stop, err = c.Commands.Register(m.ID, p.ID(preset.ID), p.Command{Title: preset.Title, Icon: "plus", Transactional: true, Enabled: func(s *p.Scope) bool { return s.Lookup("prg:document.read-only") != true }, Run: func(ctx context.Context, in p.Invocation, args p.Args) error {
			t := e.From(in)
			v := t.View
			o, edit, err := v.Instantiate(p.ID(preset.ID), v.Camera.World(v.Cursor), "")
			if err != nil {
				return err
			}
			if err := t.Tx.Insert(o); err != nil {
				return err
			}
			t.After = append(t.After, func() {
				v.Select(o.ID)
				if edit {
					v.BeginEdit(o.ID)
				}
			})
			return nil
		}})
		if err != nil {
			return nil, err
		}
		group.Add(stop)
	}
	for _, desc := range m.Contributes.Renderers {
		stop, err := c.Render.Renderers.Register(m.ID, p.ID(desc.ID), func(o g.Object, detail r.Detail) r.Shape {
			shape := r.Shape{Color: desc.Fill, Stroke: desc.Stroke, Radius: desc.Radius, Width: 2, FontSize: o.Properties.Number("fontSize", 32)}
			if detail >= r.Title {
				shape.Text = o.Properties.String(desc.TextKey)
				if detail == r.Title {
					shape.Text, _, _ = strings.Cut(shape.Text, "\n")
				}
			}
			return shape
		})
		if err != nil {
			return nil, err
		}
		group.Add(stop)
	}
	for _, policy := range m.Contributes.Policies {
		if len(policy.Thresholds) != 4 || !slices.IsSorted(policy.Thresholds) || policy.Thresholds[0] < 0 {
			return nil, fmt.Errorf("LOD 阈值无效")
		}
		stop, err := c.Render.Policies.Register(m.ID, p.ID(policy.ID), r.Policy{Title: policy.Title, Evaluate: func(o g.Object, m r.Metrics) r.Detail {
			for i, h := range policy.Thresholds {
				if m.Height < h {
					return r.Detail(i)
				}
			}
			return r.Full
		}})
		if err != nil {
			return nil, err
		}
		group.Add(stop)
	}
	for _, cmd := range m.Contributes.Commands {
		if !slices.Contains(m.Permissions, "graph.layout") {
			return nil, fmt.Errorf("布局命令缺少 graph.layout 声明")
		}
		when, err := p.Compile(cmd.When)
		if err != nil {
			return nil, err
		}
		condition := "!prg:document.read-only"
		if strings.TrimSpace(cmd.When) != "" {
			condition += " && (" + cmd.When + ")"
		}
		stop, err := c.Commands.Register(m.ID, p.ID(cmd.ID), p.Command{Title: cmd.Title, Icon: "tree", Condition: condition, Enabled: func(s *p.Scope) bool { return s.Lookup("prg:document.read-only") != true && when.Allows(s) }, Run: func(ctx context.Context, in p.Invocation, args p.Args) error {
			return layout(ctx, e.From(in).View, in.Selection, runtime, cmd.Export, args)
		}})
		if err != nil {
			return nil, err
		}
		group.Add(stop)
	}
	for _, b := range m.Contributes.Keybindings {
		binding := p.Binding{Key: b.Key, Condition: b.When, Action: p.Action{Command: p.ID(b.Command)}, Priority: 10}
		if _, err := p.NewKeys([]p.Binding{binding}, 0); err != nil {
			return nil, err
		}
		if binding.Command.Owner() != m.ID {
			return nil, fmt.Errorf("扩展只能绑定自身命令")
		}
		stop, err := c.Bindings.Register(m.ID, BindingID(b), binding)
		if err != nil {
			return nil, err
		}
		group.Add(stop)
	}
	for _, panel := range m.Contributes.Panels {
		if _, ok := c.Commands.Get(p.ID(panel.Command)); !ok || p.ID(panel.Command).Owner() != m.ID || len(panel.Fields) > 32 {
			return nil, fmt.Errorf("扩展面板无效")
		}
		fields := map[string]bool{}
		for _, field := range panel.Fields {
			if fields[field.ID] || field.ID == "" || !slices.Contains([]string{"numberInput", "textInput", "select"}, field.Type) || field.Type == "select" && !slices.Contains(field.Options, field.Value) {
				return nil, fmt.Errorf("面板字段 %s 无效", field.ID)
			}
			fields[field.ID] = true
		}
		stop, err := h.Panels.Register(m.ID, p.ID(panel.ID), panel)
		if err != nil {
			return nil, err
		}
		group.Add(stop)
	}
	if h.RegisterMenus != nil {
		stop, err := h.RegisterMenus(m.ID, m.Contributes)
		if err != nil {
			return nil, err
		}
		group.Add(stop)
	}
	ok = true
	return sync.OnceFunc(group.Close), nil
}
func layout(ctx context.Context, v *e.View, ids []string, rt *Runtime, export string, args p.Args) error {
	if v.ReadOnly {
		return fmt.Errorf("文档只读")
	}
	snap := v.Doc.Snapshot()
	var nodes []g.Object
	children := map[string][]string{}
	incoming := map[string]bool{}
	for _, o := range snap.Objects {
		if len(o.Ends) > 1 {
			children[o.Ends[0]] = append(children[o.Ends[0]], o.Ends[1:]...)
			for _, id := range o.Ends[1:] {
				incoming[id] = true
			}
		} else if v.Catalog.Types.Can(o, e.Movable) {
			nodes = append(nodes, o)
		}
	}
	plan, err := rt.Layout(ctx, export, map[string]any{"nodes": nodes, "children": children, "document": snap.ID, "revision": snap.Revision, "selection": ids, "args": args})
	if err != nil {
		return err
	}
	spacing := plan.Spacing
	if raw := args["spacing"]; raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > 10000 {
			return fmt.Errorf("间距应在 1 至 10000 之间")
		}
		spacing = float64(n)
	}
	ranks := map[string]int{}
	var queue []string
	for _, o := range nodes {
		if !incoming[o.ID] {
			queue = append(queue, o.ID)
			ranks[o.ID] = 0
		}
	}
	for len(queue) > 0 {
		key := queue[0]
		queue = queue[1:]
		for _, child := range children[key] {
			if _, seen := ranks[child]; !seen {
				ranks[child] = ranks[key] + 1
				queue = append(queue, child)
			}
		}
	}
	row := map[int]int{}
	from, to := map[string]g.Rect{}, map[string]g.Rect{}
	err = v.Doc.Apply(snap.Revision, true, func(tx *g.Tx) error {
		for _, o := range nodes {
			if err := ctx.Err(); err != nil {
				return err
			}
			level := ranks[o.ID]
			from[o.ID] = o.Bounds
			x, y := float64(level)*(300+spacing), float64(row[level])*(100+spacing)
			if args["direction"] == "向下" {
				x, y = float64(row[level])*(300+spacing), float64(level)*(100+spacing)
			}
			if len(plan.Positions) > 0 {
				pos, ok := plan.Positions[o.ID]
				if !ok {
					delete(from, o.ID)
					continue
				}
				x, y = pos[0], pos[1]
			}
			if !v.Catalog.Types.Can(o, e.Movable) {
				return fmt.Errorf("对象已不可移动")
			}
			o.Bounds[0] = x
			o.Bounds[1] = y
			row[level]++
			to[o.ID] = o.Bounds
			tx.Put(o)
		}
		if len(plan.Positions) > 0 && len(to) != len(plan.Positions) {
			return fmt.Errorf("布局结果包含无效对象")
		}
		return nil
	})
	if err != nil {
		return err
	}
	if !v.ReduceMotion {
		v.Animation = &e.Transition{From: from, To: to, Revision: v.Doc.Revision(), Start: time.Now(), Duration: 320 * time.Millisecond}
	}
	return nil
}
