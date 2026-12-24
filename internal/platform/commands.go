package platform

import (
	"context"
	"fmt"
	"maps"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

type When func(*Scope) bool

func (w When) Allows(s *Scope) bool { return w == nil || w(s) }

var token = regexp.MustCompile(`^(?:hasCapability|[a-z0-9_][a-z0-9_.:-]*|'[^']*'|"[^"]*"|&&|[|][|]|>=|<=|==|!=|[()!<>])`)

// Compile the expression once, then evaluate it against the current focus chain.
func Compile(expr string) (When, error) {
	var parts []string
	for rest := strings.TrimSpace(expr); rest != ""; {
		part := token.FindString(rest)
		if part == "" {
			return nil, fmt.Errorf("无效条件 %q", rest)
		}
		parts = append(parts, part)
		rest = strings.TrimSpace(rest[len(part):])
	}
	if len(parts) == 0 {
		return nil, nil
	}
	if len(parts) > 256 {
		return nil, fmt.Errorf("条件过长")
	}
	p := condition{words: parts}
	fn, err := p.parse(0)
	if err != nil {
		return nil, err
	}
	if len(p.words) != 0 {
		return nil, fmt.Errorf("条件中有多余的 %q", p.words[0])
	}
	return func(s *Scope) bool { return fn(s) == true }, nil
}

type condition struct{ words []string }
type value func(*Scope) any

func (p *condition) pop() string {
	if len(p.words) == 0 {
		return ""
	}
	v := p.words[0]
	p.words = p.words[1:]
	return v
}

var levels = map[string]int{"||": 1, "&&": 2, "==": 3, "!=": 3, ">": 3, "<": 3, ">=": 3, "<=": 3}

func (p *condition) parse(minLevel int) (value, error) {
	word := p.pop()
	var left value
	switch word {
	case "!", "(":
		level := 0
		if word == "!" {
			level = 4
		}
		inner, err := p.parse(level)
		if err != nil {
			return nil, err
		}
		if word == "!" {
			left = func(s *Scope) any { return inner(s) != true }
		} else {
			if p.pop() != ")" {
				return nil, fmt.Errorf("条件缺少右括号")
			}
			left = inner
		}
	case "hasCapability":
		if p.pop() != "(" {
			return nil, fmt.Errorf("能力条件缺少左括号")
		}
		id := ID(strings.Trim(p.pop(), "'\""))
		if id.Validate() != nil || p.pop() != ")" {
			return nil, fmt.Errorf("无效能力 %q", id)
		}
		left = func(s *Scope) any { return s.Can(id) }
	case "true", "false":
		left = func(*Scope) any { return word == "true" }
	default:
		if word == "" {
			return nil, fmt.Errorf("条件缺少操作数")
		}
		if word[0] == '\'' || word[0] == '"' {
			left = func(*Scope) any { return word[1 : len(word)-1] }
		} else if n, err := strconv.ParseFloat(word, 64); err == nil {
			left = func(*Scope) any { return n }
		} else {
			id := ID(word)
			if err := id.Validate(); err != nil {
				return nil, err
			}
			left = func(s *Scope) any {
				v := s.Lookup(id)
				if i, ok := v.(int); ok {
					return float64(i)
				}
				return v
			}
		}
	}
	for len(p.words) > 0 && levels[p.words[0]] > minLevel {
		op := p.pop()
		a := left
		b, err := p.parse(levels[op])
		if err != nil {
			return nil, err
		}
		left = func(s *Scope) any {
			switch op {
			case "&&":
				return a(s) == true && b(s) == true
			case "||":
				return a(s) == true || b(s) == true
			case "==":
				return reflect.DeepEqual(a(s), b(s))
			case "!=":
				return !reflect.DeepEqual(a(s), b(s))
			}
			x, ok := a(s).(float64)
			y, valid := b(s).(float64)
			if !ok || !valid {
				return false
			}
			switch op {
			case ">":
				return x > y
			case "<":
				return x < y
			case ">=":
				return x >= y
			default:
				return x <= y
			}
		}
	}
	return left, nil
}

type Args map[string]string
type Action struct {
	Command ID   `json:"command"`
	Args    Args `json:"args,omitempty"`
}
type Invocation struct {
	Source, Document, Editor string
	Trigger                  string
	Keys                     *Keys
	Selection                []string
	Scope                    *Scope
	Target                   any
}
type Command struct {
	Title         string
	Icon          string
	Arguments     []Argument
	Prompt        bool // Ask for missing arguments on interactive invocation.
	Category      string
	Checked       When
	Transactional bool
	Macro         []Action
	Condition     string // Original expression for inspecting compiled Enabled predicates.
	Enabled       When
	Validate      func(Args) error
	Run           func(context.Context, Invocation, Args) error
	Hold          func(Invocation, Args) (Release, error)
}

// Argument describes a named input for native action editors. Validate is
// authoritative for all invocation paths, including imported bindings.
type Argument struct {
	Key, Label, Default string
	Options             []string
	Color               bool
	Multiline           bool
}
type Commands struct{ Registry[Command] }

type Batch func(context.Context, Invocation, func(Invocation) error) error

// Expand macros before beginning an edit so a recursive macro cannot partially run.
func (c *Commands) Sequence(ctx context.Context, in Invocation, actions []Action, batch Batch) error {
	var steps []Action
	stack := map[ID]bool{}
	var expand func([]Action) error
	expand = func(list []Action) error {
		for _, a := range list {
			cmd, ok := c.Get(a.Command)
			if !ok || !c.Available(a, in) {
				return fmt.Errorf("命令 %s 不可用", a.Command)
			}
			if stack[a.Command] || len(stack) >= 32 || len(steps) >= 4096 {
				return fmt.Errorf("宏递归或过长 %s", a.Command)
			}
			if len(cmd.Macro) == 0 {
				steps = append(steps, a)
				continue
			}
			stack[a.Command] = true
			if err := expand(cmd.Macro); err != nil {
				return err
			}
			delete(stack, a.Command)
		}
		return nil
	}
	if err := expand(actions); err != nil {
		return err
	}
	for len(steps) > 0 {
		n := 0
		for n < len(steps) {
			cmd, ok := c.Get(steps[n].Command)
			if !ok || !cmd.Transactional {
				break
			}
			n++
		}
		if n == 0 || batch == nil {
			if err := c.Execute(ctx, in, steps[0]); err != nil {
				return err
			}
			steps = steps[1:]
			continue
		}
		err := batch(ctx, in, func(target Invocation) error {
			for _, a := range steps[:n] {
				if err := c.Execute(ctx, target, a); err != nil {
					return err
				}
			}
			return ctx.Err()
		})
		if err != nil {
			return err
		}
		steps = steps[n:]
	}
	return nil
}

func (c *Commands) Available(a Action, in Invocation) bool {
	cmd, ok := c.Get(a.Command)
	return ok && cmd.Enabled.Allows(in.Scope) && (cmd.Prompt && len(a.Args) == 0 || cmd.Validate == nil || cmd.Validate(a.Args) == nil)
}
func (c *Commands) Execute(ctx context.Context, in Invocation, a Action) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	cmd, ok := c.Get(a.Command)
	if ok && len(cmd.Macro) > 0 {
		return c.Sequence(ctx, in, []Action{a}, nil)
	}
	if !ok || cmd.Run == nil {
		return fmt.Errorf("命令 %s 不可用", a.Command)
	}
	if !cmd.Enabled.Allows(in.Scope) {
		return fmt.Errorf("当前上下文禁止执行 %s", a.Command)
	}
	if cmd.Validate != nil {
		if err := cmd.Validate(a.Args); err != nil {
			return err
		}
	}
	in.Selection = slices.Clone(in.Selection)
	return cmd.Run(ctx, in, maps.Clone(a.Args))
}
func (c *Commands) Search(query string) []ID {
	var matches []ID
	for _, id := range c.IDs() {
		cmd, ok := c.Get(id)
		if ok && strings.Contains(strings.ToLower(cmd.Title+" "+string(id)), strings.ToLower(query)) {
			matches = append(matches, id)
		}
	}
	return matches
}
