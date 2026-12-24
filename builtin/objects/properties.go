package objects

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode"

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
func numeric(field, label string, low, high, step, initial float64) e.PropertyEditor {
	return e.PropertyEditor{Field: field, Label: label, Number: &e.NumberRange{Min: low, Max: high, Step: step, Default: initial}, Validate: func(s string) error {
		n, err := strconv.ParseFloat(s, 64)
		if err != nil || !(n >= low && n <= high) {
			return fmt.Errorf("请输入 %g 到 %g 之间的数值", low, high)
		}
		return nil
	}}
}
func registerEditors(c *e.Catalog, group *p.Group) error {
	for _, field := range []e.PropertyEditor{
		{Field: "text", Label: "文字", Multiline: true}, {Field: "details", Label: "详细信息", Multiline: true}, {Field: "tags", Label: "标签", Tokens: true},
		{Field: "url", Label: "网址"}, {Field: "reference", Label: "引用地址"}, {Field: "formula", Label: "公式", Multiline: true}, {Field: "asset", Label: "附件", ReadOnly: true}, {Field: "locked", Label: "锁定", ReadOnly: true},
		{Field: "color", Label: "颜色", Color: true, Validate: validateColor}, {Field: "stroke", Label: "描边颜色", Color: true, Validate: validateColor}, {Field: "borderStyle", Label: "边框", Options: []string{"solid", "dashed", "none"}},
		numeric("width", "宽度", 0, 100000, 1, 0), numeric("fontSize", "字号", 6, 512, 1, 32), numeric("strokeWidth", "线宽", .1, 128, .1, 2),
		{Field: "fontFamily", Label: "字体"}, numeric("fontWeight", "字重", 100, 900, 100, 400),
		{Field: "arrowType", Label: "箭头样式", Options: []string{"default", "hollow-triangle", "filled-triangle", "hollow-diamond", "filled-diamond"}},
		{Field: "arrow", Label: "箭头", Options: []string{"none", "start", "end", "both"}}, {Field: "lineType", Label: "线型", Options: []string{"solid", "dashed", "double"}}, {Field: "route", Label: "路径", Options: []string{"line", "curve", "orthogonal", "arc", "spline"}}, {Field: "endpoint", Hidden: true},
		numeric("offset", "圆弧偏移", -100000, 100000, 1, 0), {Field: "controls", Label: "控制点", Multiline: true}, numeric("alpha", "样条参数", 0, 1, .01, .5), numeric("tension", "张力", 0, 1, .01, 0), numeric("textPosition", "标签位置", 0, 1, .01, .5),
		{Field: "sourcePort", Label: "起点方向", Options: []string{"auto", "up", "right", "down", "left"}},
		{Field: "targetPort", Label: "终点方向", Options: []string{"auto", "up", "right", "down", "left"}},
	} {
		var name strings.Builder
		name.WriteString("prg:property.")
		for _, ch := range field.Field {
			if unicode.IsUpper(ch) {
				name.WriteByte('-')
			}
			name.WriteRune(unicode.ToLower(ch))
		}
		stop, err := c.PropertyEditors.Register("prg", p.ID(name.String()), field)
		if err != nil {
			return err
		}
		group.Add(stop)
	}
	return nil
}
