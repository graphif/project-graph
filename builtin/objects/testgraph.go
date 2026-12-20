package objects

import (
	"context"
	"fmt"
	"math/rand/v2"
	"strconv"
	"time"

	e "github.com/graphif/project-graph/internal/editor"
	g "github.com/graphif/project-graph/internal/graph"
	p "github.com/graphif/project-graph/internal/platform"
)

func createTestGraph(columns, rows int, connected bool) handler {
	return func(ctx context.Context, in p.Invocation, _ p.Args) error {
		target := e.From(in)
		v := target.View
		count := columns * rows
		pitch := g.Point{X: 280, Y: 144}
		if columns > rows {
			pitch.Y = 240
		}
		width, height := float64(columns)*pitch.X, float64(rows)*pitch.Y
		area := g.Rect{v.Camera.Center.X - width/2, v.Camera.Center.Y - height/2, width, height}
		if existing := v.Scene.Nodes.Bounds(); v.Scene.Nodes.Len() > 0 && existing.Intersects(area) {
			area[0] = existing[0] + existing[2] + pitch.X
		}

		var nodes []g.Object
		textType, ok := v.Catalog.Types.Resolve(Text)
		if !ok || textType.Measure == nil {
			return fmt.Errorf("文本节点预设不可用")
		}
		if connected {
			nodes = make([]g.Object, count)
		}
		for i := range count {
			if err := ctx.Err(); err != nil {
				return err
			}
			x := area[0] + (float64(i%columns)+.5)*pitch.X
			y := area[1] + (float64(i/columns)+.5)*pitch.Y
			if !connected {
				// Limit the scatter to each cell so every label stays reachable.
				x += rand.Float64()*48 - 24
				y += rand.Float64()*48 - 24
			}
			node, err := v.Catalog.Types.Create(Text, g.Point{})
			if err != nil {
				return err
			}
			node.Properties.Set("text", "节点 "+strconv.Itoa(i+1))
			box := textType.Measure(node)
			node.Bounds = box.Move(g.Point{X: x, Y: y}.Sub(box.Center()))
			if err := target.Tx.Insert(node); err != nil {
				return err
			}
			if connected {
				nodes[i] = node
			}
		}
		for i, node := range nodes {
			if err := ctx.Err(); err != nil {
				return err
			}
			for _, j := range GridTargets(i, columns, rows) {
				link, err := v.Catalog.Types.Create(Line, g.Point{})
				if err != nil {
					return err
				}
				link.Ends = []string{node.ID, nodes[j].ID}
				link.Bounds = node.Bounds.Union(nodes[j].Bounds)
				if err := target.Tx.Insert(link); err != nil {
					return err
				}
			}
		}
		target.After = append(target.After, func() {
			v.Cancel()
			v.Select()
			v.Camera.Fit(area, 280*time.Millisecond, time.Now())
		})
		return nil
	}
}

// GridTargets returns the two M9 test links for a cell in a complete grid of at least 3×3.
func GridTargets(i, columns, rows int) [2]int {
	next := 1
	if i%columns == columns-1 {
		next = -2
	}
	var targets [2]int
	for k, dy := range []int{-1, 1} {
		if i/columns+dy < 0 || i/columns+dy >= rows {
			dy *= -2
		}
		targets[k] = i + next + dy*columns
	}
	return targets
}
