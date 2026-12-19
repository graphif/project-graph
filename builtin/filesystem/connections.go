package filesystem

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"
	"sync"

	"github.com/graphif/project-graph/internal/base"
	"github.com/graphif/project-graph/internal/graph"
	r "github.com/graphif/project-graph/internal/platform/resources"
	"github.com/zalando/go-keyring"
)

var changeConnections sync.Mutex

func (m *Remote) AddConnection(ctx context.Context, store *r.Service, config r.URI, c Connection, password string) (r.URI, error) {
	if err := ctx.Err(); err != nil {
		return r.URI{}, err
	}
	c.Title = strings.TrimSpace(c.Title)
	c.Host = strings.TrimSpace(c.Host)
	if c.Title == "" || c.Host == "" || strings.ContainsAny(c.Host, "/@?# \\\t\r\n") || strings.Contains(c.Host, ":") && net.ParseIP(c.Host) == nil || c.Port < 1 || c.Port > 65535 {
		return r.URI{}, fmt.Errorf("请填写名称、服务器和端口")
	}
	if strings.ContainsAny(c.Root, "\\\r\n\x00") {
		return r.URI{}, fmt.Errorf("远程目录无效")
	}
	switch c.Scheme {
	case "sftp":
		if c.KnownHosts == "" {
			return r.URI{}, fmt.Errorf("请选择 SSH 已知主机文件")
		}
		if c.IdentityFile != "" {
			if _, err := sshAuth(c, password); err != nil {
				return r.URI{}, err
			}
		}
	case "webdav", "webdavs", "ftp", "ftps":
	default:
		return r.URI{}, fmt.Errorf("不支持的连接协议")
	}
	c.ID = c.Title
	if strings.ContainsAny(c.ID, " /@?#:\\%\t\r\n") {
		c.ID = graph.NewID()
	}
	root, err := base.NewURI(c.Scheme, c.ID, "/")
	if err != nil {
		return r.URI{}, fmt.Errorf("连接名称无效")
	}
	changeConnections.Lock()
	defer changeConnections.Unlock()
	if err := ctx.Err(); err != nil {
		return r.URI{}, err
	}
	var entries []json.RawMessage
	opt := r.Options{CreateOnly: true, ContentType: "application/json"}
	file, info, err := store.Open(ctx, config)
	if err == nil {
		defer file.Close()
		if err := json.NewDecoder(io.LimitReader(file, 1<<20)).Decode(&entries); err != nil {
			return r.URI{}, err
		}
		opt.Expected, opt.CreateOnly = info.Version, false
	} else if !errors.Is(err, r.ErrMissing) {
		return r.URI{}, err
	}
	for _, raw := range entries {
		var existing Connection
		if err := json.Unmarshal(raw, &existing); err != nil {
			return r.URI{}, err
		}
		if existing.ID == c.ID || existing.Title == c.Title || existing.ID == c.Title {
			return r.URI{}, fmt.Errorf("连接名称已存在")
		}
	}
	c.CredentialRef = ""
	if password != "" {
		c.CredentialRef = "remote-" + graph.NewID()
	}
	raw, err := json.Marshal(c)
	if err != nil {
		return r.URI{}, err
	}
	data, err := json.MarshalIndent(append(entries, raw), "", "  ")
	if err != nil {
		return r.URI{}, err
	}
	if len(data) > 1<<20 {
		return r.URI{}, fmt.Errorf("连接配置过大")
	}
	if password != "" {
		if err := keyring.Set("Project Graph", c.CredentialRef, password); err != nil {
			return r.URI{}, err
		}
	}
	if _, err = store.Write(ctx, config, bytes.NewReader(data), opt); err != nil {
		if c.CredentialRef != "" {
			err = errors.Join(err, keyring.Delete("Project Graph", c.CredentialRef))
		}
		return r.URI{}, err
	}
	m.mu.Lock()
	if m.Connections == nil {
		m.Connections = map[string]Connection{}
	}
	m.Connections[c.ID] = c
	m.mu.Unlock()
	return root, nil
}
