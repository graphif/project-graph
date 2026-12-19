package main

import (
	"log"
	"math"
	"strconv"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
	"github.com/graphif/project-graph/builtin/objects"
	"github.com/graphif/project-graph/builtin/presentation"
	e "github.com/graphif/project-graph/internal/editor"
	g "github.com/graphif/project-graph/internal/graph"
	w "github.com/graphif/project-graph/internal/workbench"
)

var regressionNames = []string{"viewport-full", "viewport-screen", "dense-full", "dense-adaptive"}

type regressionScene struct {
	scene      int
	catalog    *e.Catalog
	stage      *w.Stage
	characters int
}

func newRegressionScene() *regressionScene {
	c := new(e.Catalog)
	if _, err := objects.Register(c); err != nil {
		log.Fatal(err)
	}
	if _, err := presentation.Register(c); err != nil {
		log.Fatal(err)
	}
	return &regressionScene{scene: -1, catalog: c}
}
func (r *regressionScene) configure(scene int) {
	if r.stage != nil {
		r.stage.View.Close()
	}
	r.scene = scene
	r.characters = 0
	columns, rows, z := 10, 10, .5
	if scene >= 2 {
		columns, rows, z = 40, 25, .15
	}
	doc := g.New(r.catalog.Types)
	n := columns * rows
	err := doc.Edit(func(tx *g.Tx) error {
		for i := 0; i < n; i++ {
			o, err := r.catalog.Types.Create(objects.Text, g.Point{})
			if err != nil {
				return err
			}
			o.ID = strconv.Itoa(i)
			o.Properties.Set("text", samples[i%len(samples)])
			r.characters += utf8.RuneCountInString(samples[i%len(samples)])
			def, _ := r.catalog.Types.Resolve(o.Type)
			o.Bounds = def.Measure(o)
			x := (float64(i%columns) + .5 - float64(columns)/2) * 2048 / float64(columns) / z
			y := (float64(i/columns) + .5 - float64(rows)/2) * 1152 / float64(rows) / z
			o.Bounds = o.Bounds.Move(g.Point{X: x, Y: y}.Sub(o.Bounds.Center()))
			tx.Put(o)
			next := 1
			if i%columns == columns-1 {
				next = -2
			}
			for _, direction := range []int{-1, 1} {
				dy := direction
				if i/columns+dy < 0 || i/columns+dy >= rows {
					dy *= -2
				}
				link, err := r.catalog.Types.Create(objects.Line, g.Point{})
				if err != nil {
					return err
				}
				link.Ends = []string{o.ID, strconv.Itoa(i + next + dy*columns)}
				tx.Put(link)
			}
		}
		return nil
	})
	if err != nil {
		log.Fatal(err)
	}
	view := e.New(r.catalog, doc)
	view.Camera.Set(g.Point{}, z)
	config := r.catalog.Defaults
	config.Policy = presentation.Full
	if scene == 1 {
		config.Policy = presentation.Screen
	} else if scene == 3 {
		config.Policy = presentation.Adaptive
	}
	view.Pipeline.Configure(config)
	r.stage = w.NewStage(view, func(err error) { log.Print(err) })
	r.stage.Direct = *redraw
}
func (r *regressionScene) draw(p *ui.Painter, b ui.Rect, elapsed float64) {
	camera := &r.stage.View.Camera
	camera.Center.X = 8 * math.Sin(4*elapsed) / camera.Zoom()
	r.stage.Draw(p, b)
}
