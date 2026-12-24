package objects

import (
	"encoding/hex"
	"math"

	e "github.com/graphif/project-graph/internal/editor"
	g "github.com/graphif/project-graph/internal/graph"
	p "github.com/graphif/project-graph/internal/platform"
)

func (s *shortcuts) colors() {
	const when = "hasCapability('prg:styleable')"
	for _, item := range []struct {
		id                g.ID
		title, key, value string
	}{
		{"prg:color.red", "设为红色", "; r e d", "#ef4444"},
		{"prg:color.reset", "重置颜色", "; 0", ""},
		{"prg:color.transparent", "设为透明色", "; t 0", "#0b2d0e00"},
	} {
		s.edit(item.id, item.title, "palette", item.key, when, each(e.Styleable, func(o *g.Object, _ p.Args) error {
			if item.value == "" {
				delete(o.Properties, "color")
			} else {
				o.Properties.Set("color", item.value)
			}
			return nil
		}))
	}
	for _, item := range []struct {
		id              g.ID
		title, key      string
		brightness, hue int
	}{
		{"prg:color.brighter", "提高亮度", "b .", 20, 0}, {"prg:color.darker", "降低亮度", "b ,", -20, 0},
		{"prg:color.hue-up", "色相增加 30°", "alt+shift+up", 0, 30}, {"prg:color.hue-down", "色相减少 30°", "alt+shift+down", 0, -30},
		{"prg:color.hue-major-up", "色相增加 90°", "alt+shift+home", 0, 90}, {"prg:color.hue-major-down", "色相减少 90°", "alt+shift+end", 0, -90},
	} {
		s.edit(item.id, item.title, "palette", item.key, when, each(e.Styleable, func(o *g.Object, _ p.Args) error {
			raw := o.Properties.String("color")
			if raw == "" {
				raw = "#808080"
			}
			if err := validateColor(raw); err != nil {
				return err
			}
			channels, err := hex.DecodeString(raw[1:])
			if err != nil {
				return err
			}
			if item.hue != 0 {
				rotateHue(channels, item.hue)
			} else {
				for i := range 3 {
					channels[i] = byte(max(0, min(255, int(channels[i])+item.brightness)))
				}
			}
			o.Properties.Set("color", "#"+hex.EncodeToString(channels))
			return nil
		}))
	}
}

// Rotate within the six RGB hue sectors, retaining the minimum, maximum and alpha.
func rotateHue(rgb []byte, degrees int) {
	r, g, b := float64(rgb[0]), float64(rgb[1]), float64(rgb[2])
	low, high := min(r, g, b), max(r, g, b)
	span := high - low
	if span == 0 {
		return
	}
	var h float64
	switch high {
	case r:
		h = (g - b) / span
	case g:
		h = 2 + (b-r)/span
	case b:
		h = 4 + (r-g)/span
	}
	h = math.Mod(h+float64(degrees)/60+6, 6)
	for i, offset := range []float64{5, 3, 1} {
		k := math.Mod(h+offset, 6)
		value := max(0, min(1, 4-k, k))
		rgb[i] = byte(math.Round(high - span*value))
	}
}
