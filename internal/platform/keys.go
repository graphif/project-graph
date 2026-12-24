package platform

import (
	"fmt"
	"maps"
	"runtime"

	"slices"
	"strings"
	"time"
)

type Binding struct {
	Action
	Replaces   ID     `json:"replaces,omitempty"`
	Key        string `json:"key"`
	Condition  string `json:"when,omitempty"`
	Group      string `json:"group,omitempty"`
	Priority   int    `json:"priority,omitempty"`
	Continuous bool   `json:"continuous,omitempty"`
	Exclusive  bool   `json:"-"`
	Disabled   bool   `json:"disabled,omitempty"`
	enabled    When
}

type branch struct {
	next map[string]*branch
	end  []Binding
}
type Keys struct {
	root      branch
	bindings  []Binding
	Timeout   time.Duration
	Last      time.Time
	held      map[string]Group
	Pending   []string
	Next      []string
	Trace     []string
	Conflicts []string
	delayed   []Binding
	pressed   map[string]bool
}

// KeybindingID gives the default binding a stable identity independent of the
// physical shortcut. Additional bindings use a named suffix such as .alternate.
func KeybindingID(command ID) ID {
	return ID(strings.Replace(string(command), ":", ":key.", 1))
}

func NormalizeKey(key string) string {
	parts := strings.Split(strings.ToLower(key), "+")
	mods := map[string]bool{}
	for i, part := range parts {
		switch part {
		case "control":
			part = "ctrl"
		case "cmd", "win", "super", "command":
			part = "meta"
		case "mod":
			part = "ctrl"
			if runtime.GOOS == "darwin" {
				part = "meta"
			}
		case "option":
			part = "alt"
		case "esc":
			part = "escape"
		case "return":
			part = "enter"
		case "·", "`":
			part = "backquote"
		case " ":
			part = "space"
		}
		if part == "" || mods[part] {
			return ""
		}
		if i == len(parts)-1 {
			var ordered []string
			for _, mod := range []string{"ctrl", "alt", "shift", "meta"} {
				if mods[mod] {
					ordered = append(ordered, mod)
				}
			}
			if len(ordered) != i {
				return ""
			}
			return strings.Join(append(ordered, part), "+")
		}
		mods[part] = true
	}
	return ""
}

func validKey(name string) bool {
	if len(name) == 1 {
		return strings.Contains("abcdefghijklmnopqrstuvwxyz0123456789-=,./;'[]\\", name)
	}
	switch name {
	case "enter", "backspace", "tab", "space", "delete", "insert", "home", "end", "pageup", "pagedown", "left", "right", "up", "down", "backquote", "back", "forward":
		return true
	case "f1", "f2", "f3", "f4", "f5", "f6", "f7", "f8", "f9", "f10", "f11", "f12":
		return true
	}
	return false
}

func NewKeys(bindings []Binding, timeout time.Duration) (*Keys, error) {
	k := &Keys{Timeout: timeout, held: map[string]Group{}, pressed: map[string]bool{}}
	for _, b := range bindings {
		steps := strings.Fields(strings.ToLower(b.Key))
		for i, step := range steps {
			steps[i] = NormalizeKey(step)
			if !validKey(physical(steps[i])) {
				return nil, fmt.Errorf("无法识别按键「%s」，连续按键请用空格分隔", step)
			}
		}
		b.Key = strings.Join(steps, " ")
		if len(steps) == 0 || b.Continuous && len(steps) != 1 {
			return nil, fmt.Errorf("快捷键无效 %s", b.Key)
		}
		w, err := Compile(b.Condition)
		if err != nil {
			return nil, err
		}
		b.enabled = w
		k.bindings = append(k.bindings, b)
		n := &k.root
		for _, step := range steps {
			if n.next == nil {
				n.next = map[string]*branch{}
			}
			if n.next[step] == nil {
				n.next[step] = &branch{}
			}
			n = n.next[step]
		}
		for _, old := range n.end {
			if old.Priority == b.Priority && old.Continuous == b.Continuous && (old.Group == "" || old.Group != b.Group) {
				k.Conflicts = append(k.Conflicts, fmt.Sprintf("%s: %s / %s", b.Key, old.Command, b.Command))
			}
		}
		n.end = append(n.end, b)
	}
	return k, nil
}

// Shortcut returns a binding that wins in this context without changing pending input.
func (k *Keys) Shortcut(c *Commands, in Invocation, action Action) string {
	if k == nil {
		return ""
	}
	var best *Binding
	for i := range k.bindings {
		b := &k.bindings[i]
		if b.Disabled || b.Command != action.Command || !maps.Equal(b.Args, action.Args) || best != nil && best.Priority > b.Priority {
			continue
		}
		n := &k.root
		for _, key := range strings.Fields(b.Key) {
			n = n.next[key]
		}
		var probe Keys
		for _, winner := range probe.choose(n.end, c, in, b.Continuous) {
			if !winner.Disabled && winner.Command == action.Command && maps.Equal(winner.Args, action.Args) {
				best = b
				break
			}
		}
	}
	if best == nil {
		return ""
	}
	return best.Key
}
func (k *Keys) Clear() { k.Pending = nil; k.delayed = nil; k.Next = nil; k.Last = time.Time{} }
func (k *Keys) Cancel() {
	k.Clear()
	for key := range k.pressed {
		k.Up(key)
	}
}
func physical(key string) string {
	return key[strings.LastIndexByte(key, '+')+1:]
}
func (k *Keys) Up(key string) {
	key = physical(NormalizeKey(key))
	delete(k.pressed, key)
	if stop := k.held[key]; stop != nil {
		delete(k.held, key)
		stop.Close()
	}
}
func (k *Keys) Down(key string) bool { return k.pressed[physical(NormalizeKey(key))] }
func possible(b Binding, c *Commands, in Invocation) bool {
	return b.enabled.Allows(in.Scope) && (b.Disabled || c.Available(b.Action, in))
}
func (k *Keys) choose(list []Binding, c *Commands, in Invocation, hold bool) []Binding {
	var out []Binding
	for _, b := range list {
		if b.Continuous != hold {
			continue
		}
		if !possible(b, c, in) {
			k.Trace = append(k.Trace, string(b.Command)+" 条件不满足")
			continue
		}
		if len(out) > 0 {
			first := out[0]
			if b.Priority < first.Priority {
				continue
			}
			if b.Priority != first.Priority || first.Group == "" || first.Group != b.Group || b.Disabled || first.Disabled {
				out = nil
			}
		}
		out = append(out, b)
	}
	return out
}
func (n *branch) available(c *Commands, in Invocation) bool {
	for _, b := range n.end {
		if !b.Continuous && possible(b, c, in) {
			return true
		}
	}
	for _, child := range n.next {
		if child.available(c, in) {
			return true
		}
	}
	return false
}
func (k *Keys) finish(c *Commands, in Invocation) []Action {
	defer k.Clear()
	var result []Action
	for _, b := range k.delayed {
		if !b.Disabled && possible(b, c, in) {
			result = append(result, b.Action)
			k.Trace = append(k.Trace, b.Key+" → "+string(b.Command))
		}
	}
	return result
}
func (k *Keys) Expire(now time.Time, c *Commands, in Invocation) []Action {
	if k.Timeout > 0 && !k.Last.IsZero() && now.Sub(k.Last) >= k.Timeout {
		return k.finish(c, in)
	}
	return nil
}
func (k *Keys) Press(key string, now time.Time, c *Commands, in Invocation) ([]Action, error) {
	key = NormalizeKey(key)
	if key == "escape" || in.Scope.Lookup("prg:input.composing") == true || in.Scope.Lookup("prg:input.focus") == true {
		k.Cancel()
		return nil, nil
	}
	button := physical(key)
	if button == "" || k.pressed[button] || button == "ctrl" || button == "shift" || button == "alt" || button == "meta" {
		return nil, nil
	}
	k.pressed[button] = true
	in.Trigger = button
	k.Trace = []string{key}
	out := k.Expire(now, c, in)
	if n := k.root.next[key]; n != nil {
		for _, b := range k.choose(n.end, c, in, true) {
			if b.Exclusive && slices.Contains(k.Next, key) {
				continue
			}
			if b.Disabled {
				continue
			}
			cmd, ok := c.Get(b.Command)
			if !ok || cmd.Hold == nil {
				continue
			}
			release, err := cmd.Hold(in, b.Args)
			if err != nil {
				k.Up(button)
				return out, err
			}
			if release != nil {
				k.held[button] = append(k.held[button], release)
			}
			if b.Exclusive {
				k.Clear()
				// A pie trigger can also start a sequence. Choosing a slice or
				// cancelling clears it, releasing in the center keeps it alive.
				for step, child := range n.next {
					if child.available(c, in) {
						k.Next = append(k.Next, step)
					}
				}
				if len(k.Next) > 0 {
					slices.Sort(k.Next)
					k.Pending = []string{key}
					k.Last = now
				}
				return nil, nil
			}
		}
	}
	steps := append(slices.Clone(k.Pending), key)
	for len(steps) > 0 {
		n := &k.root
		for _, step := range steps {
			n = n.next[step]
			if n == nil {
				break
			}
		}
		if n != nil {
			winners := k.choose(n.end, c, in, false)
			var next []string
			for step, child := range n.next {
				if child.available(c, in) {
					next = append(next, step)
				}
			}
			if len(winners) > 0 || len(next) > 0 {
				k.Pending, k.Next, k.Last = steps, next, now
				slices.Sort(next)
				if len(winners) > 0 {
					k.delayed = winners
				}
				if len(next) == 0 {
					out = append(out, k.finish(c, in)...)
				}
				return out, nil
			}
		}
		if len(k.delayed) > 0 {
			out = append(out, k.finish(c, in)...)
			steps = []string{key}
			continue
		}
		steps = steps[1:]
	}
	k.Clear()
	return out, nil
}
