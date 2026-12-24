package main

import (
	"flag"
	"fmt"
	"log"
	"math"
	"os"
	"runtime"
	"slices"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var (
	redraw   = flag.Bool("redraw", false, "draw the M9 document every frame without viewport texture reuse")
	duration = flag.Duration("duration", time.Minute, "sampling time per scene")
	rounds   = flag.Int("rounds", 3, "repetitions of all scenes")
)

func main() {
	flag.Parse()
	if *duration <= 0 || *rounds < 1 {
		log.Fatal("duration and rounds must be positive")
	}
	mygo.App.SetName("Project Graph")
	run := &experiment{}
	mygo.App.WhenReady(run.open)
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
	if !run.finished {
		log.Fatal("M9 interrupted before all samples finished")
	}
}

type experiment struct {
	editor                     *regressionScene
	inputAt                    time.Duration
	response                   []time.Duration
	gpuDraws                   int
	visibleNodes, visibleEdges int64
	scene, round               int
	box                        ui.Rect
	scale                      float32
	now                        func() time.Duration
	start, previous, warmUntil time.Duration
	drew                       bool
	generation, interval       []time.Duration
	mem                        runtime.MemStats
	finished                   bool
}

func (e *experiment) open() {
	e.now = sampleClock()
	e.editor = newRegressionScene()
	d := mygo.Screen.PrimaryDisplay()
	scale := float64(d.ScaleFactor)
	fmt.Printf("go=%s os=%s/%s scale=%.2f uncapped=%q frame_stats=%q gpu=%q\n", runtime.Version(), runtime.GOOS, runtime.GOARCH, scale, os.Getenv("MYGO_UNCAPPED"), os.Getenv("MYGO_FRAME_STATS"), os.Getenv("MYGO_GPU"))
	win := mygo.NewWindow(mygo.WindowOptions{
		Title:          "Project Graph · 绘制测量",
		Width:          int(math.Round(2560 / scale)),
		Height:         int(math.Round(1440 / scale)),
		UseContentSize: true,
		Frameless:      true,
		DisableResize:  true,
		DisableShadow:  true,
		DisableFocus:   true,
		Content:        ui.View(e.view),
	})
	fmt.Printf("native=%t\n", win.Page() == nil)
}

func (e *experiment) view() {
	ctx := ui.Current()
	ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).OnPointer(func(ev ui.PointerEvent) {
		if ev.Kind == ui.PointerPress && ev.Button == 1 {
			mygo.App.Quit()
		}
	}).Draw(e.draw)
	ui.AfterFrame(func() {
		if e.finished || !e.drew {
			return
		}
		e.drew = false
		now := e.now()
		if now < e.warmUntil {
			return
		}
		if e.start == 0 {
			e.visibleNodes, e.visibleEdges, e.gpuDraws = 0, 0, 0
			runtime.ReadMemStats(&e.mem)
			e.start = e.now()
			e.previous = e.start
			return
		}
		e.interval = append(e.interval, now-e.previous)
		e.visibleNodes += int64(e.editor.stage.Stats.Nodes)
		e.visibleEdges += int64(e.editor.stage.Stats.Edges)
		e.response = append(e.response, now-e.inputAt)
		e.previous = now
		if now-e.start < *duration {
			return
		}
		e.report(now - e.start)
		e.scene++
		if e.scene == len(regressionNames) {
			e.scene = 0
			e.round++
		}
		if e.round == *rounds {
			e.finished = true
			ctx.Post(func() { mygo.App.Quit() })
		}
		e.warmUntil = e.now() + time.Second
		e.start = 0
		e.interval = e.interval[:0]
		e.generation = e.generation[:0]
		e.response = e.response[:0]
	})
}

func (e *experiment) draw(p *ui.Painter, r ui.Rect) {
	if e.finished {
		return
	}
	if r.W <= 0 || r.H <= 0 {
		return
	}
	if r != e.box || p.Scale() != e.scale {
		e.box, e.scale = r, p.Scale()
		capacity := int(min(1_000_000, duration.Seconds()*360+1))
		e.interval = make([]time.Duration, 0, capacity)
		e.generation = make([]time.Duration, 0, capacity)
		e.warmUntil = e.now() + time.Second
		e.start = 0
		fmt.Printf("canvas=%.0fx%.0fpx scale=%.2f\n", r.W*p.Scale(), r.H*p.Scale(), p.Scale())
	}
	if e.editor.scene != e.scene {
		e.editor.configure(e.scene)
		e.warmUntil = e.now() + time.Second
	}
	p.AnimationFrame()
	e.drew = true
	t0 := e.now()
	e.inputAt = t0
	e.editor.draw(p, r, (t0 - e.warmUntil).Seconds())
	if e.start != 0 {
		e.generation = append(e.generation, e.now()-t0)
		if p.Accelerated() {
			e.gpuDraws++
		}
	}
}

func quantile(sorted []time.Duration, percent int) float64 {
	return float64(sorted[(len(sorted)*percent-1)/100]) / float64(time.Millisecond)
}

func (e *experiment) report(elapsed time.Duration) {
	var mem runtime.MemStats
	runtime.ReadMemStats(&mem)
	slices.Sort(e.interval)
	slices.Sort(e.generation)
	n := len(e.interval)
	late := 0
	target := 240
	if e.scene%2 == 1 {
		target = 120
	}
	for _, dt := range e.interval {
		if dt > 3*time.Second/time.Duration(2*target) {
			late++
		}
	}
	name := regressionNames[e.scene]
	fmt.Printf("round=%d scene=%s seconds=%.4f frames=%d fps=%.2f interval_ms(p50/p95/p99/max)=%.4f/%.4f/%.4f/%.4f late_pct=%.3f draw_ms(p95/p99)=%.5f/%.5f B_per_frame=%.1f allocs_per_frame=%.2f gc=%d heap_MiB=%.2f",
		e.round+1, name, elapsed.Seconds(), n, float64(n)/elapsed.Seconds(),
		quantile(e.interval, 50), quantile(e.interval, 95), quantile(e.interval, 99), quantile(e.interval, 100), 100*float64(late)/float64(n),
		quantile(e.generation, 95), quantile(e.generation, 99), float64(mem.TotalAlloc-e.mem.TotalAlloc)/float64(n), float64(mem.Mallocs-e.mem.Mallocs)/float64(n), mem.NumGC-e.mem.NumGC, float64(mem.HeapAlloc)/(1<<20))
	fmt.Printf(" draws=%d gpu_draws=%d", len(e.generation), e.gpuDraws)
	slices.Sort(e.response)
	fmt.Printf(" redraw=%t characters=%d scene_generations_including_warmup=%d", *redraw, e.editor.characters, e.editor.stage.Generated)
	fmt.Printf(" standard_hz=%d pan_to_callback_ms(p50/p95)=%.4f/%.4f last_lod_levels=%v", target, quantile(e.response, 50), quantile(e.response, 95), e.editor.stage.Stats.Levels)
	fmt.Printf(" nodes_per_frame=%.1f edges_per_frame=%.1f", float64(e.visibleNodes)/float64(n), float64(e.visibleEdges)/float64(n))
	fmt.Println()
}
