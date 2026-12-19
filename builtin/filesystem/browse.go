package filesystem

import (
	"context"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"path"
	"strconv"
	"strings"

	"github.com/graphif/project-graph/internal/base"
	r "github.com/graphif/project-graph/internal/platform/resources"
)

func (m *Remote) locations(scheme string) []r.Location {
	m.mu.RLock()
	defer m.mu.RUnlock()
	var places []r.Location
	for id, c := range m.Connections {
		if c.Scheme != scheme {
			continue
		}
		root, err := base.NewURI(c.Scheme, id, "/")
		if err == nil {
			label := c.Title
			if label == "" {
				label = id
			}
			places = append(places, r.Location{Title: label, Root: root, ReadOnly: c.ReadOnly})
		}
	}
	return places
}

func (m *Remote) List(ctx context.Context, u r.URI) ([]r.Info, error) {
	c, name, err := m.resolve(u)
	if err != nil {
		return nil, err
	}
	var items []r.Info
	if c.Scheme == "webdav" || c.Scheme == "webdavs" {
		items, err = m.webdavList(ctx, c, name)
	} else {
		session, err := m.dial(ctx, c)
		if err != nil {
			return nil, err
		}
		defer session.close()
		entries, listErr := session.list(name)
		if listErr != nil {
			return nil, listErr
		}
		items = entries
	}
	if err != nil {
		return nil, err
	}
	out := items[:0]
	seen := map[string]bool{}
	for _, item := range items {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if item.Name == "" || item.Name == "." || item.Name == ".." || strings.ContainsAny(item.Name, "/\\\x00\r\n") || seen[item.Name] {
			continue
		}
		seen[item.Name] = true
		item.URI, err = base.NewURI(c.Scheme, u.Authority(), path.Join(u.Path(), item.Name))
		if err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, nil
}

func (m *Remote) webdavList(ctx context.Context, c Connection, dir string) ([]r.Info, error) {
	const fields = `<propfind xmlns="DAV:"><prop><resourcetype/><getcontentlength/><getlastmodified/><getetag/></prop></propfind>`
	resp, err := m.request(ctx, c, "PROPFIND", strings.TrimSuffix(dir, "/")+"/", strings.NewReader(fields), r.Options{ContentType: "application/xml; charset=utf-8"})
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var listing struct {
		XMLName xml.Name `xml:"multistatus"`
		Entries []struct {
			Href  string `xml:"href"`
			Props []struct {
				Status   string    `xml:"status"`
				Folder   *struct{} `xml:"prop>resourcetype>collection"`
				Size     string    `xml:"prop>getcontentlength"`
				Modified string    `xml:"prop>getlastmodified"`
				Version  string    `xml:"prop>getetag"`
			} `xml:"propstat"`
		} `xml:"response"`
	}
	if err := xml.NewDecoder(io.LimitReader(resp.Body, 16<<20)).Decode(&listing); err != nil {
		return nil, fmt.Errorf("无法读取 WebDAV 目录: %w", err)
	}
	var items []r.Info
	for _, entry := range listing.Entries {
		ref, err := resp.Request.URL.Parse(entry.Href)
		if err != nil || ref.Host != resp.Request.URL.Host || ref.Scheme != resp.Request.URL.Scheme {
			continue
		}
		clean := path.Clean(ref.Path)
		if clean == dir || path.Dir(clean) != dir || strings.Contains(strings.ToLower(ref.EscapedPath()), "%2f") {
			continue
		}
		item := r.Info{Name: path.Base(clean)}
		valid := false
		for _, prop := range entry.Props {
			status := strings.Fields(prop.Status)
			if len(status) < 2 || status[1] != "200" {
				continue
			}
			valid = true
			item.Directory = item.Directory || prop.Folder != nil
			if prop.Size != "" {
				item.Size, _ = strconv.ParseInt(prop.Size, 10, 64)
			}
			if prop.Modified != "" {
				item.Modified, _ = http.ParseTime(prop.Modified)
			}
			if prop.Version != "" {
				item.Version = prop.Version
			}
		}
		if valid {
			items = append(items, item)
		}
	}
	return items, nil
}
