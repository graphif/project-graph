package menus

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
)

const fileLimit = 2 << 20

type menuFile struct {
	Version int        `json:"version"`
	Menus   *Overrides `json:"menus"`
}

func (c *Catalog) Export(options Overrides) ([]byte, error) {
	if err := c.Validate(options); err != nil {
		return nil, err
	}
	data, err := json.MarshalIndent(menuFile{Version: 1, Menus: &options}, "", "  ")
	if len(data) > fileLimit {
		return nil, fmt.Errorf("菜单配置超过 2 MiB")
	}
	return data, err
}

// ReadFile only decodes the file. The UI thread validates contributions
// against the current catalog immediately before replacing the draft.
func ReadFile(reader io.Reader) (Overrides, error) {
	data, err := io.ReadAll(io.LimitReader(reader, fileLimit+1))
	if err != nil {
		return Overrides{}, err
	}
	if len(data) > fileLimit {
		return Overrides{}, fmt.Errorf("菜单配置超过 2 MiB")
	}
	var file menuFile
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&file); err != nil {
		return Overrides{}, fmt.Errorf("无法读取菜单配置: %w", err)
	}
	if file.Version != 1 || file.Menus == nil || dec.Decode(new(any)) != io.EOF {
		return Overrides{}, fmt.Errorf("请选择 Project Graph 导出的菜单配置")
	}
	return *file.Menus, nil
}
