package base

import (
	"fmt"
	"net/url"
	"strings"
)

type ID string

func ParseID(s string) (ID, error) {
	colon := strings.IndexByte(s, ':')
	if colon < 0 {
		return "", fmt.Errorf("%q 第 %d 字节缺少命名空间分隔符", s, len(s)+1)
	}
	first := true
	for i, c := range s {
		if c == '.' || i == colon {
			if first {
				return "", fmt.Errorf("%q 第 %d 字节存在空段", s, i+1)
			}
			first = true
			continue
		}
		if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '_' || c == '-' && !first) {
			return "", fmt.Errorf("%q 第 %d 字节字符无效", s, i+1)
		}
		first = false
	}
	if first {
		return "", fmt.Errorf("%q 末尾第 %d 字节存在空段", s, len(s)+1)
	}
	return ID(s), nil
}

func (id ID) Owner() string   { owner, _, _ := strings.Cut(string(id), ":"); return owner }
func (id ID) Validate() error { _, err := ParseID(string(id)); return err }
func (id ID) Under(prefix ID) bool {
	return id == prefix || strings.HasPrefix(string(id), string(prefix)+".")
}

type URI struct{ value url.URL }

func ParseURI(s string) (URI, error) {
	u, err := url.Parse(s)
	if err != nil || u.Scheme == "" || u.User != nil || strings.ContainsAny(s, "\\\r\n\t") {
		return URI{}, fmt.Errorf("资源地址无效，请使用协议和不包含登录信息的路径")
	}
	if _, err := url.PathUnescape(u.RawQuery); err != nil {
		return URI{}, fmt.Errorf("查询参数编码无效")
	}
	if u.Opaque != "" {
		if _, err := url.PathUnescape(u.Opaque); err != nil {
			return URI{}, fmt.Errorf("地址编码无效")
		}
	}
	return URI{value: *u}, nil
}
func NewURI(scheme, host, path string) (URI, error) {
	u := url.URL{Scheme: scheme, Host: host, Path: path}
	return ParseURI(u.String())
}
func (u URI) Scheme() string    { return u.value.Scheme }
func (u URI) Authority() string { return u.value.Host }
func (u URI) Path() string {
	if u.value.Opaque != "" {
		return u.value.Opaque
	}
	return u.value.Path
}
func (u URI) Query() string             { return u.value.RawQuery }
func (u URI) Fragment() string          { return u.value.Fragment }
func (u URI) String() string            { return u.value.String() }
func (u URI) WithFragment(s string) URI { u.value.Fragment = s; u.value.RawFragment = ""; return u }
func (u URI) WithScheme(s string) URI   { u.value.Scheme = s; return u }
