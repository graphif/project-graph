package presentation

import (
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/graphif/project-graph/internal/base"
	w "github.com/graphif/project-graph/internal/workbench"
)

func openContent(win *w.Window) error {
	st := win.Current.Stage()
	v := st.View
	ids := v.Selected()
	if len(ids) != 1 {
		return fmt.Errorf("请选择一个对象")
	}
	o, ok := v.Doc.Get(ids[0])
	if !ok {
		return fmt.Errorf("对象已移除")
	}
	if key := o.Properties.String("asset"); key != "" {
		return win.OpenMedia(o.Properties.String("text"), key, v.Doc.File(key))
	}
	if address := o.Properties.String("url"); address != "" {
		u, err := url.Parse(address)
		if err != nil || u.Hostname() == "" || u.User != nil || u.Scheme != "https" && u.Scheme != "http" {
			return fmt.Errorf("请输入完整的 HTTP 或 HTTPS 网址")
		}
		win.Context.OpenURLThen(u.String(), win.Report)
		return nil
	}
	ref := strings.TrimSpace(o.Properties.String("reference"))
	if ref == "" {
		return fmt.Errorf("请先设置内容地址")
	}
	if id, ok := strings.CutPrefix(ref, "#node="); ok {
		obj := v.Scene.Get(id)
		if obj == nil {
			return fmt.Errorf("引用的节点不存在")
		}
		v.Select(id)
		v.Camera.Fit(obj.Bounds, 280*time.Millisecond, time.Now())
		return nil
	}
	u, err := base.ParseURI(ref)
	if err != nil {
		binding := win.Current.Handle.Binding()
		source, lookupErr := win.Documents.Resources.Lookup(binding.URI)
		if lookupErr != nil {
			return lookupErr
		}
		if source.Resolve == nil {
			return fmt.Errorf("该资源不支持相对引用")
		}
		u, err = source.Resolve(binding.URI, ref)
		if err != nil {
			return err
		}
	}
	win.Open(u)
	return nil
}
