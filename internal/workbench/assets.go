package workbench

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"io"
	"path/filepath"
	"slices"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/graphif/project-graph/internal/base"
	e "github.com/graphif/project-graph/internal/editor"
	g "github.com/graphif/project-graph/internal/graph"
	r "github.com/graphif/project-graph/internal/platform/resources"
	_ "golang.org/x/image/bmp"
	_ "golang.org/x/image/webp"
)

type picture struct {
	bitmap *ui.Bitmap
	svg    *ui.SVG
}

func decodePicture(name string, data []byte) (*picture, g.Point, error) {
	if len(data) == 0 {
		return nil, g.Point{}, fmt.Errorf("附件 %s 为空或缺失", name)
	}
	if strings.EqualFold(filepath.Ext(name), ".svg") {
		svg, err := ui.ParseSVG(data)
		if err != nil {
			return nil, g.Point{}, err
		}
		w, h := svg.Size()
		return &picture{svg: svg}, g.Point{X: float64(w), Y: float64(h)}, nil
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, g.Point{}, err
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > 64<<20/cfg.Height {
		return nil, g.Point{}, fmt.Errorf("图片像素数超出限制")
	}
	bitmap, err := ui.DecodeBitmapScaled(data, 4096)
	if err != nil {
		return nil, g.Point{}, err
	}
	w, h := bitmap.Size()
	return &picture{bitmap: bitmap}, g.Point{X: float64(w), Y: float64(h)}, nil
}

func (d *painter) picture(key string, box ui.Rect) bool {
	if pic, known := d.images[key]; known {
		if pic == nil {
			return false
		}
		if pic.bitmap != nil {
			d.brush.Image(pic.bitmap, box, ui.Contain)
		} else {
			d.brush.Image(pic.svg, box, ui.Contain)
		}
		return true
	}
	ctx := d.stage.theme
	if ctx == nil {
		return false
	}
	if d.images == nil {
		d.images = map[string]*picture{}
	}
	d.images[key] = nil
	doc := d.stage.View.Doc
	version := d.files
	go func() {
		pic, _, err := decodePicture(key, doc.File(key))
		ctx.Post(func() {
			if ctx != d.stage.theme || version != doc.FileRevision() || d.images == nil {
				return
			}
			if err != nil {
				d.stage.Error(err)
				return
			}
			d.images[key] = pic
			d.stage.Invalidate()
		})
	}()
	return false
}

func (w *Window) readAttachment(ctx context.Context, u base.URI, preset e.Preset) (*e.Attachment, error) {
	src, info, err := w.Documents.Resources.Open(ctx, u)
	if err != nil {
		return nil, err
	}
	const maxBytes = 256 << 20
	data, err := io.ReadAll(io.LimitReader(r.Reader{Context: ctx, Source: src}, maxBytes+1))
	closeErr := src.Close()
	if err != nil {
		return nil, err
	}
	if closeErr != nil {
		return nil, closeErr
	}
	if len(data) > maxBytes {
		return nil, fmt.Errorf("附件超过 256 MiB")
	}
	file := &e.Attachment{Name: filepath.Base(info.Name), Data: data}
	ext := strings.TrimPrefix(strings.ToLower(filepath.Ext(file.Name)), ".")
	if !slices.Contains(preset.Extensions, ext) {
		return nil, fmt.Errorf("请选择%s文件", preset.Title)
	}
	if preset.Image {
		_, file.Size, err = decodePicture(file.Name, data)
		if err != nil {
			return nil, err
		}
	}
	return file, ctx.Err()
}

func (w *Window) chooseAttachment(st *Stage, plan *e.Plan, preset e.Preset) {
	ctx := w.Context
	if w.Setup.LocalURI == nil {
		w.report(fmt.Errorf("文件选择器不可用"))
		return
	}
	revision := st.View.Doc.Revision()
	presets := w.Editor.Presets.Version()
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: w.Native, Title: "导入" + preset.Title, Filters: []mygo.FileFilter{{Name: preset.Title, Extensions: preset.Extensions}}})
		if err == nil && len(paths) == 0 {
			return
		}
		var uri base.URI
		var file *e.Attachment
		if err == nil {
			uri, err = w.Setup.LocalURI(paths[0])
		}
		if err == nil {
			file, err = w.readAttachment(context.Background(), uri, preset)
		}
		ctx.Post(func() {
			if err != nil {
				w.report(err)
				return
			}
			if w.Current == nil || w.Current.Stage() != st || st.View.Doc.Revision() != revision || w.Editor.Presets.Version() != presets {
				w.report(fmt.Errorf("目标已改变，请重新导入"))
				return
			}
			plan.Attachment = file
			st.Refresh(st.View.Create(context.Background(), plan))
		})
	}()
}
