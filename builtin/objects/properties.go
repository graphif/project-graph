package objects

import (
	"fmt"
	"regexp"
	"strconv"

	e "github.com/graphif/project-graph/internal/editor"
	p "github.com/graphif/project-graph/internal/platform"
)

var hexColor = regexp.MustCompile(`^#([a-fA-F0-9]{6}|[a-fA-F0-9]{8})$`)

func validateColor(val string) error {
	if val != "" && !hexColor.MatchString(val) {
		return fmt.Errorf("颜色应为 #RRGGBB 或 #RRGGBBAA")
	}
	return nil
}
func bounded(low, high float64) func(string) error {
	return func(s string) error {
		n, err := strconv.ParseFloat(s, 64)
		if err != nil || !(n >= low && n <= high) {
			return fmt.Errorf("请输入 %g 到 %g 之间的数值", low, high)
		}
		return nil
	}
}
func registerEditors(c *e.Catalog, group *p.Group) error {
	for i, field := range []e.PropertyEditor{
		{Field: "text", Label: "文字", Multiline: true}, {Field: "details", Label: "详细信息", Multiline: true}, {Field: "tags", Label: "标签"},
		{Field: "url", Label: "网址"}, {Field: "reference", Label: "引用地址"}, {Field: "formula", Label: "公式", Multiline: true}, {Field: "asset", Label: "附件", ReadOnly: true}, {Field: "locked", Label: "锁定", ReadOnly: true},
		{Field: "color", Label: "颜色", Validate: validateColor}, {Field: "stroke", Label: "描边颜色", Validate: validateColor}, {Field: "borderStyle", Label: "边框", Options: []string{"solid", "dashed", "none"}},
		{Field: "width", Label: "宽度", Validate: bounded(0, 100000)}, {Field: "fontSize", Label: "字号", Validate: bounded(6, 512)}, {Field: "strokeWidth", Label: "线宽", Validate: bounded(.1, 128)},
		{Field: "arrow", Label: "箭头", Options: []string{"none", "start", "end", "both"}}, {Field: "lineType", Label: "线型", Options: []string{"solid", "dashed"}}, {Field: "route", Label: "路径", Options: []string{"line", "curve", "orthogonal", "arc", "spline"}}, {Field: "endpoint", Label: "端口方向", Options: []string{"auto", "down"}},
		{Field: "offset", Label: "圆弧偏移", Validate: bounded(-100000, 100000)}, {Field: "controls", Label: "控制点", Multiline: true}, {Field: "alpha", Label: "样条参数", Validate: bounded(0, 1)}, {Field: "tension", Label: "张力", Validate: bounded(0, 1)}, {Field: "textPosition", Label: "标签位置", Validate: bounded(0, 1)},
	} {
		stop, err := c.PropertyEditors.Register("prg", p.ID(fmt.Sprintf("prg:property.%d", i)), field)
		if err != nil {
			return err
		}
		group.Add(stop)
	}
	return nil
}
