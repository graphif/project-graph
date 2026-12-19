package workbench

import (
	"bytes"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo/audio"
	_ "github.com/egoist/mygo/audio/aac"
	_ "github.com/egoist/mygo/audio/mp3"
	_ "github.com/egoist/mygo/audio/vorbis"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/video"
	m "github.com/graphif/project-graph/internal/workbench/menus"
)

type mediaView struct {
	title string
	video *ui.VideoPlayer
	audio *audio.Player
	image *picture
}

func (w *Window) OpenMedia(title, key string, data []byte) error {
	if len(data) == 0 {
		return fmt.Errorf("附件不存在 %s", key)
	}
	view := &mediaView{title: title}
	var err error
	switch strings.ToLower(filepath.Ext(key)) {
	case ".mp3", ".ogg", ".wav", ".m4a":
		view.audio, err = audio.OpenStream(bytes.NewReader(data))
	case ".mov", ".mp4", ".webm":
		view.video, err = video.OpenData(data)
	default:
		view.image, _, err = decodePicture(key, data)
	}
	if err != nil {
		return err
	}
	w.media.Set(view)
	return nil
}
func (w *Window) mediaDialog(v *mediaView, panel ui.Element) {
	panel.Label("媒体预览").Style(s.Width(640), s.MaxWidth(640), s.MaxHeight(s.Percent(94)), panelMotion)
	heading("play", v.title)
	if v.image != nil {
		if v.image.bitmap != nil {
			ui.Image(v.image.bitmap).Fit(ui.Contain).Style(s.Width(s.Fill), s.Height(360))
		} else {
			ui.Image(v.image.svg).Fit(ui.Contain).Style(s.Width(s.Fill), s.Height(360))
		}
	}
	if v.audio != nil {
		v.audio.Play()
		ui.OnCleanup(func() { v.audio.Close() })
	}
	if v.video != nil {
		ui.Video(v.video).Fit(ui.Contain).Style(s.Width(s.Fill), s.Height(360))
		ui.OnCleanup(func() { v.video.Close() })
		ui.Dynamic(func() {
			if err := v.video.Err(); err != nil {
				ui.Text(err.Error())
			}
		})
	}
	ui.Row().Style(s.Gap(8)).Children(func() {
		if v.image == nil {
			m.Button("播放", "play", false, func() {
				if v.audio != nil {
					v.audio.Play()
				} else {
					v.video.Play()
				}
			})
			m.Button("暂停", "pause", false, func() {
				if v.audio != nil {
					v.audio.Pause()
				} else {
					v.video.Pause()
				}
			})
		}
		ui.Spacer()
		ui.PrimaryButton("关闭").OnClick(func() { w.media.Set(nil) })
	})
}
