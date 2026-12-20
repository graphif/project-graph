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

var errOldCredential = errors.New("连接配置已更新，但移除旧凭据失败")

func (m *Remote) Connection(root r.URI) (Connection, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	c, ok := m.Connections[root.Authority()]
	return c, ok && c.Scheme == root.Scheme()
}

func (c Connection) SameLogin(other Connection) bool {
	return c.Scheme == other.Scheme && c.Host == other.Host && c.Port == other.Port && c.Username == other.Username && c.IdentityFile == other.IdentityFile && c.Implicit == other.Implicit
}

func (m *Remote) AddConnection(ctx context.Context, store *r.Service, config r.URI, c Connection, password string) (r.URI, error) {
	return m.SaveConnection(ctx, store, config, Connection{}, c, password, false)
}

func (m *Remote) SaveConnection(ctx context.Context, store *r.Service, config r.URI, previous, c Connection, password string, forget bool) (r.URI, error) {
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
	c.ID = previous.ID
	if c.ID == "" {
		c.ID = c.Title
		if strings.ContainsAny(c.ID, " /@?#:\\%\t\r\n") {
			c.ID = graph.NewID()
		}
	}
	root, err := base.NewURI(c.Scheme, c.ID, "/")
	if err != nil {
		return r.URI{}, fmt.Errorf("连接名称无效")
	}
	c.CredentialRef = ""
	if password != "" {
		c.CredentialRef = "remote-" + graph.NewID()
	} else if !forget && previous.SameLogin(c) {
		c.CredentialRef = previous.CredentialRef
	}
	switch c.Scheme {
	case "sftp":
		if c.KnownHosts == "" {
			return r.URI{}, fmt.Errorf("请选择 SSH 已知主机文件")
		}
		if c.IdentityFile != "" && (password != "" || forget || !previous.SameLogin(c)) {
			if _, err := sshAuth(c, password); err != nil {
				return r.URI{}, err
			}
		}
	case "webdav", "webdavs", "ftp", "ftps":
	default:
		return r.URI{}, fmt.Errorf("不支持的连接协议")
	}
	if err := m.writeConnection(ctx, store, config, previous, c, password); err != nil {
		if errors.Is(err, errOldCredential) {
			return root, err
		}
		return r.URI{}, err
	}
	return root, nil
}

func (m *Remote) RemoveConnection(ctx context.Context, store *r.Service, config r.URI, previous Connection) error {
	if previous.ID == "" {
		return fmt.Errorf("请选择要删除的连接")
	}
	return m.writeConnection(ctx, store, config, previous, Connection{}, "")
}

func (m *Remote) writeConnection(ctx context.Context, store *r.Service, config r.URI, previous, next Connection, password string) error {
	changeConnections.Lock()
	defer changeConnections.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	var entries []json.RawMessage
	opt := r.Options{CreateOnly: true, ContentType: "application/json"}
	file, info, err := store.Open(ctx, config)
	if err == nil {
		err = json.NewDecoder(io.LimitReader(file, 1<<20)).Decode(&entries)
		file.Close()
		if err != nil {
			return err
		}
		opt.Expected, opt.CreateOnly = info.Version, false
	} else if !errors.Is(err, r.ErrMissing) {
		return err
	}
	index := -1
	used := false
	for i, raw := range entries {
		var existing Connection
		if err := json.Unmarshal(raw, &existing); err != nil {
			return err
		}
		if previous.ID != "" && existing.ID == previous.ID {
			if existing != previous || index != -1 {
				return r.ErrConflict
			}
			index = i
			continue
		}
		if next.ID != "" && (existing.ID == next.ID || existing.Title == next.Title || existing.ID == next.Title || existing.Title == next.ID) {
			return fmt.Errorf("连接名称已存在")
		}
		if previous.CredentialRef == existing.CredentialRef {
			used = true
		}
	}
	if previous.ID != "" && index < 0 {
		return fmt.Errorf("远程连接已被删除，请重新打开文件窗口")
	}
	if next.ID == "" {
		entries = append(entries[:index], entries[index+1:]...)
	} else {
		raw, err := json.Marshal(next)
		if err != nil {
			return err
		}
		if index < 0 {
			entries = append(entries, raw)
		} else {
			entries[index] = raw
		}
	}
	data, err := json.MarshalIndent(entries, "", "  ")
	if err != nil {
		return err
	}
	if len(data) > 1<<20 {
		return fmt.Errorf("连接配置过大")
	}
	if password != "" {
		if err := keyring.Set("Project Graph", next.CredentialRef, password); err != nil {
			return err
		}
	}
	if _, err = store.Write(ctx, config, bytes.NewReader(data), opt); err != nil {
		if password != "" {
			err = errors.Join(err, keyring.Delete("Project Graph", next.CredentialRef))
		}
		return err
	}
	m.mu.Lock()
	if next.ID == "" {
		delete(m.Connections, previous.ID)
	} else {
		if m.Connections == nil {
			m.Connections = map[string]Connection{}
		}
		m.Connections[next.ID] = next
	}
	m.mu.Unlock()
	if ref := previous.CredentialRef; ref != "" && ref != next.CredentialRef && !used {
		if err := keyring.Delete("Project Graph", ref); err != nil && !errors.Is(err, keyring.ErrNotFound) {
			return fmt.Errorf("%w：%w", errOldCredential, err)
		}
	}
	return nil
}
