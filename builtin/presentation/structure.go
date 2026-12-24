package presentation

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/graphif/project-graph/builtin/objects"
	e "github.com/graphif/project-graph/internal/editor"

	p "github.com/graphif/project-graph/internal/platform"
	w "github.com/graphif/project-graph/internal/workbench"
)

func copyStructure(win *w.Window, tree, rich bool) func(p.Args) error {
	return func(p.Args) error {
		v := win.Current.Stage().View
		var result string
		if tree {
			if len(v.Selection) != 1 || v.Scene.Get(v.Selected()[0]).Object.Type != objects.Text {
				return fmt.Errorf("请选择一个文本节点作为树根")
			}
			result = treeText(v, v.Selected()[0], rich)
		} else {
			result = networkText(v, rich)
		}
		if result == "" {
			return fmt.Errorf("请选择要导出的节点")
		}
		win.Context.WriteClipboardThen(result, win.Report)
		return nil
	}
}

func treeText(v *e.View, root string, markdown bool) string {
	var out strings.Builder
	visited := map[string]bool{}
	var visit func(string, int)
	visit = func(id string, depth int) {
		if visited[id] {
			return
		}
		visited[id] = true
		node := v.Scene.Get(id)
		if node == nil || node.Object.Type != objects.Text {
			return
		}
		props := node.Object.Properties
		label, details := props.String("text"), props.String("details")
		if markdown {
			fmt.Fprintf(&out, "%s %s\n\n", strings.Repeat("#", min(6, depth+1)), label)
			if details != "" {
				out.WriteString(details + "\n\n")
			}
		} else {
			pad := strings.Repeat("\t", depth)
			out.WriteString(pad + label + "\n")
			if details != "" {
				out.WriteString(pad + "\t" + details + "\n")
			}
		}
		var children []string
		for _, key := range v.Doc.Related(id) {
			edge := v.Scene.Get(key)
			if edge != nil && len(edge.Object.Ends) == 2 && edge.Object.Ends[0] == id && edge.Object.Type != objects.Multiple {
				children = append(children, edge.Object.Ends[1])
			}
		}
		slices.SortStableFunc(children, func(a, b string) int {
			left, right := v.Scene.Bounds(a), v.Scene.Bounds(b)
			return cmp.Or(cmp.Compare(left[1], right[1]), cmp.Compare(left[0], right[0]))
		})
		for _, child := range children {
			visit(child, depth+1)
		}
	}
	visit(root, 0)
	return out.String()
}

func networkText(v *e.View, mermaid bool) string {
	var out strings.Builder
	names := map[string]string{}
	escape := strings.NewReplacer("#", "#35;", "\"", "#quot;", "<", "#60;", ">", "#62;", "|", "#124;", "\n", "<br/>")
	if mermaid {
		out.WriteString("```mermaid\ngraph TD\n")
	}
	nodes := v.Scene.Nodes.Query(v.Scene.Nodes.Bounds(), nil)
	for _, entry := range nodes {
		node := entry.Object
		if !v.Selection[node.ID] {
			continue
		}
		label := node.Properties.String("text")
		if label == "" {
			label = node.ID
		}
		if mermaid {
			names[node.ID] = fmt.Sprintf("n%d", len(names)+1)
			fmt.Fprintf(&out, "    %s[\"%s\"]\n", names[node.ID], escape.Replace(label))
		} else {
			names[node.ID] = label
			out.WriteString(label + "\n")
		}
	}
	if len(names) == 0 {
		return ""
	}
	out.WriteString("\n")
	for _, entry := range v.Scene.Edges.Query(v.Scene.Edges.Bounds(), nil) {
		edge := entry.Object
		src := names[edge.Ends[0]]
		if src == "" {
			continue
		}
		for _, end := range edge.Ends[1:] {
			dst := names[end]
			if dst == "" {
				continue
			}
			label := edge.Properties.String("text")
			arrow := "-->"
			if edge.Type == objects.Multiple || edge.Properties.String("arrow") == "none" {
				arrow = "---"
			}
			if mermaid {
				if label != "" {
					arrow += "|\"" + escape.Replace(label) + "\"|"
				}
				out.WriteString("    ")
			} else if label != "" {
				arrow = "-" + label + arrow[1:]
			}
			fmt.Fprintf(&out, "%s %s %s\n", src, arrow, dst)
		}
	}
	if mermaid {
		out.WriteString("```")
	}
	return out.String()
}
