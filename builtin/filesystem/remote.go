package filesystem

import (
	"context"
	"crypto/x509"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"
	"sync"
	"time"

	p "github.com/graphif/project-graph/internal/platform"
	r "github.com/graphif/project-graph/internal/platform/resources"
	"github.com/zalando/go-keyring"
)

type Connection struct {
	Title         string `json:"title,omitempty"`
	ID            string `json:"id"`
	Scheme        string `json:"scheme"`
	Host          string `json:"host"`
	Port          int    `json:"port"`
	Root          string `json:"root"`
	Username      string `json:"username"`
	CredentialRef string `json:"credentialRef"`
	KnownHosts    string `json:"knownHosts"`
	IdentityFile  string `json:"identityFile,omitempty"`
	Implicit      bool   `json:"implicitTLS"`
	ReadOnly      bool   `json:"readOnly"`
}
type Remote struct {
	mu          sync.RWMutex
	Connections map[string]Connection
	Secret      func(Connection) (string, error)
	Client      *http.Client
	RootCAs     *x509.CertPool
}

func Password(c Connection) (string, error) {
	if c.CredentialRef == "" {
		return "", nil
	}
	return keyring.Get("Project Graph", c.CredentialRef)
}
func (m *Remote) resolve(u r.URI) (Connection, string, error) {
	m.mu.RLock()
	c, ok := m.Connections[u.Authority()]
	m.mu.RUnlock()
	if !ok || c.Scheme != u.Scheme() || c.Host == "" || c.Port < 1 || c.Port > 65535 {
		return c, "", fmt.Errorf("未配置连接 %s", u.Authority())
	}
	if strings.ContainsAny(u.Path(), "\\\x00\r\n") || u.Query() != "" || strings.ContainsAny(c.Root, "\r\n\x00") {
		return c, "", fmt.Errorf("无效远程路径")
	}
	return c, path.Join("/", c.Root, path.Clean("/"+u.Path())), nil
}
func (c Connection) address() string { return net.JoinHostPort(c.Host, strconv.Itoa(c.Port)) }
func (c Connection) identity(name string) string {
	return fmt.Sprintf("%q@%s/%s", c.Username, c.address(), name)
}
func (m *Remote) Identity(u r.URI) (string, error) {
	c, name, err := m.resolve(u)
	if err != nil {
		return "", err
	}
	return c.identity(name), nil
}
func (m *Remote) Name(u r.URI) string {
	c, _, _ := m.resolve(u)
	name := c.Title
	if name == "" {
		name = u.Authority()
	}
	return path.Base(u.Path()) + " · " + name
}
func (m *Remote) Capabilities(ctx context.Context, u r.URI) (r.Caps, error) {
	c, _, err := m.resolve(u)
	if err != nil {
		return nil, err
	}
	return r.Caps{r.Read: true, r.Write: !c.ReadOnly, r.Directory: true, r.Conditional: c.Scheme == "webdav" || c.Scheme == "webdavs"}, ctx.Err()
}
func (m *Remote) request(ctx context.Context, c Connection, method, name string, data io.Reader, opt r.Options) (*http.Response, error) {
	scheme := "https"
	if c.Scheme == "webdav" {
		scheme = "http"
	}
	target := url.URL{Scheme: scheme, Host: c.address(), Path: name}
	req, err := http.NewRequestWithContext(ctx, method, target.String(), data)
	if err != nil {
		return nil, err
	}
	if c.Username != "" {
		secret, err := m.Secret(c)
		if err != nil {
			return nil, err
		}
		req.SetBasicAuth(c.Username, secret)
	}
	if opt.ContentType != "" {
		req.Header.Set("Content-Type", opt.ContentType)
	}
	if method == "PROPFIND" {
		req.Header.Set("Depth", "1")
	}
	if opt.CreateOnly {
		req.Header.Set("If-None-Match", "*")
	} else if opt.Expected != "" {
		req.Header.Set("If-Match", opt.Expected)
	}
	resp, err := m.Client.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode/100 != 2 {
		resp.Body.Close()
		switch resp.StatusCode {
		case 412, 409:
			return nil, r.ErrConflict
		case 403, 401:
			return nil, r.ErrReadOnly
		case 404:
			return nil, r.ErrMissing
		}
		return nil, fmt.Errorf("WebDAV %s", resp.Status)
	}
	return resp, nil
}
func (m *Remote) Register(s *r.Service) (p.Release, error) {
	if m.Secret == nil {
		m.Secret = Password
	}
	if m.Client == nil {
		m.Client = &http.Client{Timeout: 60 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	}
	var group p.Group
	for _, proto := range []struct{ name, alias string }{{"webdav", "dav"}, {"webdavs", "davs"}, {"sftp", "ssh"}, {"ftp", ""}, {"ftps", ""}} {
		reg := r.Registration{Provider: m, Scheme: proto.name, List: m.List, Locations: func() []r.Location { return m.locations(proto.name) }}
		if proto.alias != "" {
			reg.Aliases = []string{proto.alias}
		}
		stop, err := s.Register("prg", r.ID("prg:fs."+proto.name), reg)
		if err != nil {
			group.Close()
			return nil, err
		}
		group.Add(stop)
	}
	return group.Close, nil
}
