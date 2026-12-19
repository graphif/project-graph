package presentation

import (
	"go/ast"
	"go/parser"
	"go/token"
	"math"
	"strconv"

	p "github.com/graphif/project-graph/internal/platform"
	w "github.com/graphif/project-graph/internal/workbench"
)

func registerQuick(win *w.Window, group *p.Group) error {
	for _, part := range []struct {
		id                  p.ID
		prefix, title, icon string
		find                func(string) []w.Result
	}{
		{"prg:quick.file", "", "最近文件与草稿", "file", win.FileResults},
		{"prg:quick.command", ">", "命令", "commands", win.CommandResults},
		{"prg:quick.object", "@", "节点", "search", func(s string) []w.Result { return win.ObjectResults(s, false) }},
		{"prg:quick.tag", "#", "标签", "search", func(s string) []w.Result { return win.ObjectResults(s, true) }},
		{"prg:quick.position", ":", "世界坐标", "center", win.LocationResults},
		{"prg:quick.compute", "=", "计算", "copy", func(s string) []w.Result {
			if len(s) > 512 {
				return nil
			}
			expr, err := parser.ParseExpr(s)
			if err != nil {
				return nil
			}
			value := compute(expr)
			if math.IsNaN(value) || math.IsInf(value, 0) {
				return nil
			}
			answer := strconv.FormatFloat(value, 'g', 14, 64)
			return []w.Result{{Title: answer, Icon: "copy", Run: func() { win.Context.WriteClipboardThen(answer, win.Report) }}}
		}},
		{"prg:quick.help", "?", "快速访问帮助", "info", win.QuickHelp},
	} {
		stop, err := win.QuickProviders.Register("prg", part.id, w.QuickProvider{Prefix: part.prefix, Title: part.title, Icon: part.icon, Search: part.find})
		if err != nil {
			return err
		}
		group.Add(stop)
	}
	return nil
}
func compute(node ast.Expr) float64 {
	switch n := node.(type) {
	case *ast.BasicLit:
		if f, err := strconv.ParseFloat(n.Value, 64); err == nil {
			return f
		}
	case *ast.ParenExpr:
		return compute(n.X)
	case *ast.UnaryExpr:
		switch n.Op {
		case token.ADD:
			return compute(n.X)
		case token.SUB:
			return -compute(n.X)
		}
	case *ast.BinaryExpr:
		a, b := compute(n.X), compute(n.Y)
		switch n.Op {
		case token.ADD:
			return a + b
		case token.SUB:
			return a - b
		case token.MUL:
			return a * b
		case token.QUO:
			return a / b
		case token.REM:
			return math.Mod(a, b)
		}
	}
	return math.NaN()
}
