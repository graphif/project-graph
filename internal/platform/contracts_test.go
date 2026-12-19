package platform_test

import (
	"context"
	"github.com/graphif/project-graph/internal/base"
	p "github.com/graphif/project-graph/internal/platform"
	"testing"
	"time"
)

func TestContracts(t *testing.T) {
	if p.NormalizeKey("Shift+Control+P") != "ctrl+shift+p" || p.NormalizeKey("·") != "backquote" {
		t.Fatal("normalization")
	}
	for _, bad := range []string{"X:a", "a:", "abc", "a:b..c", "a:b:c", "a:-x", "a:b/c"} {
		if _, err := base.ParseID(bad); err == nil {
			t.Fatal(bad)
		}
	}
	u, err := base.ParseURI("demo://host/%E4%B8%AD?q=2#node=1")
	if err != nil || u.Path() != "/中" || u.WithFragment("").Fragment() != "" || u.Fragment() != "node=1" {
		t.Fatal(u, err)
	}
	var c p.Commands
	var starts, stops, calls int
	in := p.Invocation{Scope: &p.Scope{Values: map[p.ID]any{"demo:n": 2}, Parent: &p.Scope{Capabilities: map[p.ID]bool{"demo:write": true}}}}
	check, err := p.Compile("demo:n >= 2 && !demo:locked && hasCapability('demo:write')")
	if err != nil || !check(in.Scope) {
		t.Fatal(err)
	}
	cmd := p.Command{Enabled: check, Run: func(context.Context, p.Invocation, p.Args) error { calls++; return nil }, Hold: func(p.Invocation, p.Args) (p.Release, error) { starts++; return func() { stops++ }, nil }}
	old, err := c.Register("demo", "demo:go", cmd)
	if err != nil {
		t.Fatal(err)
	}
	old()
	_, err = c.Register("demo", "demo:go", cmd)
	if err != nil {
		t.Fatal(err)
	}
	old()
	a := p.Action{Command: "demo:go"}
	for _, src := range []string{"keyboard", "menu", "palette"} {
		in.Source = src
		if err := c.Execute(t.Context(), in, a); err != nil {
			t.Fatal(err)
		}
	}
	if calls != 3 {
		t.Fatal(calls)
	}
	keys, err := p.NewKeys([]p.Binding{{Action: a, Key: "t t t"}, {Action: a, Key: "w", Continuous: true}, {Action: a, Key: "w w"}, {Action: a, Key: "2 2", Group: "align"}, {Action: a, Key: "2 2", Group: "align"}, {Action: a, Key: "t 2 2", Condition: "demo:tree"}, {Action: a, Key: "x"}, {Action: a, Key: "x y"}, {Action: a, Key: "z"}}, 800*time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(100, 0)
	press := func(key string, want int) {
		t.Helper()
		now = now.Add(10 * time.Millisecond)
		got, err := keys.Press(key, now, &c, in)
		if err != nil || len(got) != want {
			t.Fatalf("%s: %v %v %v", key, got, keys.Trace, err)
		}
		keys.Up(key)
	}
	press("t", 0)
	press("t", 0)
	press("t", 1)
	press("t", 0)
	press("2", 0)
	press("2", 2)
	in.Scope.Values["demo:tree"] = true
	press("t", 0)
	press("2", 0)
	press("2", 1)
	press("W", 0)
	press("w", 1)
	keys.Press("w", now, &c, in)
	keys.Press("w", now, &c, in)
	keys.Cancel()
	keys.Cancel()
	if starts != 3 || stops != 3 {
		t.Fatal(starts, stops)
	}
	press("x", 0)
	press("z", 2)
	press("x", 0)
	if len(keys.Expire(now.Add(time.Second), &c, in)) != 1 {
		t.Fatal("timeout")
	}
	press("x", 0)
	press("escape", 0)
	if len(keys.Expire(now.Add(time.Second), &c, in)) != 0 {
		t.Fatal("cancel")
	}
	in.Scope.Values["demo:locked"] = true
	if c.Execute(t.Context(), in, a) == nil {
		t.Fatal("late permission change")
	}
}

func TestMacros(t *testing.T) {
	var c p.Commands
	count, batches := 0, 0
	_, err := c.Register("test", "test:one", p.Command{Transactional: true, Run: func(context.Context, p.Invocation, p.Args) error { count++; return nil }})
	if err != nil {
		t.Fatal(err)
	}
	a := p.Action{Command: "test:one"}
	b := p.Action{Command: "user:two"}
	r := p.Action{Command: "user:recurse"}
	for id, actions := range map[p.ID][]p.Action{b.Command: {a, a}, r.Command: {b, r}} {
		if _, err := c.Register("user", id, p.Command{Macro: actions}); err != nil {
			t.Fatal(err)
		}
	}
	batch := func(_ context.Context, in p.Invocation, run func(p.Invocation) error) error {
		batches++
		return run(in)
	}
	if c.Sequence(t.Context(), p.Invocation{}, []p.Action{r}, batch) == nil || count != 0 {
		t.Fatal("recursive macro executed")
	}
	if err := c.Sequence(t.Context(), p.Invocation{}, []p.Action{a, b}, batch); err != nil || count != 3 || batches != 1 {
		t.Fatal(err, count, batches)
	}
}
