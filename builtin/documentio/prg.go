package documentio

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"path"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	g "github.com/graphif/project-graph/internal/graph"
)

const MediaType = "application/vnd.project-graph"
const maxArchive = 1 << 30
const manifest = "manifest.json"
const nodes = "graph/nodes.json"
const edges = "graph/edges.json"
const sections = "graph/sections.json"
const order = "graph/order.json"

type PRG struct{}

func ReadManifest(ctx context.Context, src io.ReaderAt, size int64) (g.Props, error) {
	z, err := zip.NewReader(src, size)
	if err != nil {
		return nil, err
	}
	for _, f := range z.File {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if f.Name != manifest {
			continue
		}
		reader, err := f.Open()
		if err != nil {
			return nil, err
		}
		defer reader.Close()
		data, err := io.ReadAll(io.LimitReader(reader, (2<<20)+1))
		if err != nil {
			return nil, err
		}
		if len(data) > 2<<20 {
			return nil, fmt.Errorf("清单过大")
		}
		var meta g.Props
		if err := json.Unmarshal(data, &meta); err != nil {
			return nil, err
		}
		return meta, nil
	}
	return nil, fmt.Errorf("缺少 PRG 清单")
}

func valid(name string) bool {
	return name != "." && fs.ValidPath(name) && !strings.ContainsAny(name, "\\:\x00")
}
func (PRG) Encode(ctx context.Context, s g.Snapshot, out io.Writer) error {
	if s.ID == "" {
		return fmt.Errorf("文档缺少 ID")
	}
	files := maps.Clone(s.Files)
	if files == nil {
		files = map[string][]byte{}
	}
	for _, key := range []string{manifest, nodes, edges, sections, order} {
		if _, ok := files[key]; ok {
			return fmt.Errorf("归档条目冲突 %s", key)
		}
	}
	meta := s.Manifest.Clone()
	meta.Set("format", "project-graph")
	meta.Set("entry", "graph/")
	meta.Set("documentId", s.ID)
	meta["version"] = json.RawMessage("1")
	meta.Set("createdAt", s.Created.UTC().Format(time.RFC3339Nano))
	meta.Set("updatedAt", time.Now().UTC().Format(time.RFC3339Nano))
	if _, ok := meta["extensions"]; !ok {
		meta["extensions"] = json.RawMessage("{}")
	}
	groups := map[string][]g.Object{nodes: {}, edges: {}, sections: {}}
	ids := make([]string, 0, len(s.Objects))
	seen := map[string]bool{}
	for _, o := range s.Objects {
		if err := ctx.Err(); err != nil {
			return err
		}
		if o.ID == "" || seen[o.ID] {
			return fmt.Errorf("无效或重复 ID %s", o.ID)
		}
		seen[o.ID] = true
		name := nodes
		if len(o.Ends) > 0 {
			name = edges
		} else if o.Type == "prg:section" {
			name = sections
		}
		groups[name] = append(groups[name], o)
		ids = append(ids, o.ID)
	}
	if _, ok := files["metadata.json"]; !ok {
		files["metadata.json"] = []byte("{}")
	}
	if _, ok := files["graph/styles.json"]; !ok {
		files["graph/styles.json"] = []byte("[]")
	}
	for key, value := range map[string]any{manifest: meta, nodes: groups[nodes], edges: groups[edges], sections: groups[sections], order: ids} {
		data, err := json.Marshal(value)
		if err != nil {
			return err
		}
		files[key] = data
	}
	z := zip.NewWriter(out)
	var size int64
	for _, name := range slices.Sorted(maps.Keys(files)) {
		if err := ctx.Err(); err != nil {
			return err
		}
		if !valid(name) {
			return fmt.Errorf("无效条目 %q", name)
		}
		size += int64(len(files[name]))
		if size > maxArchive {
			return fmt.Errorf("解压大小超出限制")
		}
		method := uint16(zip.Deflate)
		switch strings.ToLower(path.Ext(name)) {
		case ".png", ".zip", ".jpg", ".jpeg", ".mp3", ".mp4", ".webp", ".ogg", ".gif", ".webm":
			method = zip.Store
		}
		w, err := z.CreateHeader(&zip.FileHeader{Name: name, Method: method})
		if err != nil {
			return err
		}
		if _, err = w.Write(files[name]); err != nil {
			return err
		}
	}
	return z.Close()
}
func (PRG) Decode(ctx context.Context, raw []byte) (g.Snapshot, error) {
	var s g.Snapshot
	z, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		return s, fmt.Errorf("无法识别原生 PRG: %w", err)
	}
	if len(z.File) > 65536 {
		return s, fmt.Errorf("归档条目过多")
	}
	files := map[string][]byte{}
	remaining := int64(maxArchive)
	for _, f := range z.File {
		if err := ctx.Err(); err != nil {
			return s, err
		}
		if f.FileInfo().IsDir() {
			continue
		}
		if _, dup := files[f.Name]; dup || !valid(f.Name) || !f.Mode().IsRegular() || f.UncompressedSize64 > uint64(remaining) {
			return s, fmt.Errorf("无效、重复或过大的条目 %q", f.Name)
		}
		reader, err := f.Open()
		if err != nil {
			return s, err
		}
		data, err := io.ReadAll(io.LimitReader(reader, remaining+1))
		closeErr := reader.Close()
		if err != nil {
			return s, err
		}
		if closeErr != nil {
			return s, closeErr
		}
		remaining -= int64(len(data))
		if remaining < 0 {
			return s, fmt.Errorf("归档解压超出限制")
		}
		files[f.Name] = data
	}
	decode := func(key string, into any) error {
		b := files[key]
		if !utf8.Valid(b) {
			return fmt.Errorf("%s 需要 UTF-8", key)
		}
		if err := json.Unmarshal(b, into); err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		delete(files, key)
		return nil
	}
	if err := decode(manifest, &s.Manifest); err != nil {
		return s, err
	}
	if s.Manifest.String("format") != "project-graph" || s.Manifest.Number("version", 0) != 1 || s.Manifest.String("entry") != "graph/" {
		return s, fmt.Errorf("不支持的 PRG 格式或版本")
	}
	s.ID = s.Manifest.String("documentId")
	if s.ID == "" {
		return s, fmt.Errorf("缺少 documentId")
	}
	s.Created, err = time.Parse(time.RFC3339Nano, s.Manifest.String("createdAt"))
	if err != nil {
		return s, err
	}
	positions := map[string]int{}
	for _, name := range []string{nodes, edges, sections} {
		if name != nodes && files[name] == nil {
			continue
		}
		var group []g.Object
		if err := decode(name, &group); err != nil {
			return s, err
		}
		if group == nil {
			return s, fmt.Errorf("%s 需要数组", name)
		}
		for _, o := range group {
			if _, dup := positions[o.ID]; dup || o.ID == "" {
				return s, fmt.Errorf("重复或空 ID %s", o.ID)
			}
			positions[o.ID] = len(s.Objects)
			s.Objects = append(s.Objects, o)
		}
	}
	if files[order] != nil {
		var ids []string
		if err := decode(order, &ids); err != nil {
			return s, err
		}
		if len(ids) != len(s.Objects) {
			return s, fmt.Errorf("对象顺序不完整")
		}
		ordered := make([]g.Object, len(ids))
		for i, id := range ids {
			j, ok := positions[id]
			if !ok {
				return s, fmt.Errorf("顺序引用无效 %s", id)
			}
			ordered[i] = s.Objects[j]
			delete(positions, id)
		}
		s.Objects = ordered
	}
	s.Files = files
	return s, nil
}
