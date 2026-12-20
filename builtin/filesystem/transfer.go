package filesystem

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/textproto"
	"os"
	"strings"
	"time"

	"github.com/graphif/project-graph/internal/graph"
	r "github.com/graphif/project-graph/internal/platform/resources"
	"github.com/jlaffaye/ftp"
	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"
)

type transfer struct {
	list   func(string) ([]r.Info, error)
	read   func(string) (io.ReadCloser, error)
	put    func(string, io.Reader) error
	rename func(string, string) error
	remove func(string) error
	close  func()
}

func sshAuth(c Connection, secret string) (ssh.AuthMethod, error) {
	if c.IdentityFile == "" {
		return ssh.Password(secret), nil
	}
	file, err := os.Open(c.IdentityFile)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > 1<<20 {
		return nil, fmt.Errorf("请选择有效的 SSH 私钥文件")
	}
	data, err := io.ReadAll(io.LimitReader(file, 1<<20))
	defer clear(data)
	if err != nil {
		return nil, err
	}
	signer, err := ssh.ParsePrivateKey(data)
	var missing *ssh.PassphraseMissingError
	if errors.As(err, &missing) {
		if secret == "" {
			return nil, fmt.Errorf("请填写 SSH 密钥口令")
		}
		passphrase := []byte(secret)
		defer clear(passphrase)
		signer, err = ssh.ParsePrivateKeyWithPassphrase(data, passphrase)
	}
	if err != nil {
		return nil, fmt.Errorf("无法加载 SSH 身份文件: %w", err)
	}
	return ssh.PublicKeys(signer), nil
}
func (m *Remote) dial(ctx context.Context, c Connection) (*transfer, error) {
	secret, err := m.Secret(c)
	if err != nil {
		return nil, err
	}
	if c.Scheme == "sftp" {
		verify, err := knownhosts.New(c.KnownHosts)
		if err != nil {
			return nil, err
		}
		auth, err := sshAuth(c, secret)
		if err != nil {
			return nil, err
		}
		conn, err := (&net.Dialer{Timeout: 12 * time.Second}).DialContext(ctx, "tcp", c.address())
		if err != nil {
			return nil, err
		}
		stop := context.AfterFunc(ctx, func() { conn.Close() })
		cleanup := func() { stop(); conn.Close() }
		conn.SetDeadline(time.Now().Add(60 * time.Second))
		sshConn, channels, requests, err := ssh.NewClientConn(conn, c.address(), &ssh.ClientConfig{User: c.Username, Auth: []ssh.AuthMethod{auth}, HostKeyCallback: verify})
		if err != nil {
			cleanup()
			return nil, err
		}
		client := ssh.NewClient(sshConn, channels, requests)
		files, err := sftp.NewClient(client)
		if err != nil {
			cleanup()
			return nil, err
		}
		rename := files.Rename
		if _, ok := files.HasExtension("posix-rename@openssh.com"); ok {
			rename = files.PosixRename
		}
		return &transfer{
			list: func(dir string) ([]r.Info, error) {
				entries, err := files.ReadDir(dir)
				if err != nil {
					return nil, err
				}
				var items []r.Info
				for _, entry := range entries {
					if !entry.IsDir() && !entry.Mode().IsRegular() {
						continue
					}
					items = append(items, r.Info{Name: entry.Name(), Directory: entry.IsDir(), Size: entry.Size(), Modified: entry.ModTime()})
				}
				return items, nil
			},
			read: func(name string) (io.ReadCloser, error) {
				f, err := files.Open(name)
				if os.IsNotExist(err) {
					return nil, r.ErrMissing
				}
				return f, err
			},
			put: func(name string, data io.Reader) error {
				file, err := files.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY)
				if err != nil {
					return err
				}
				_, err = io.Copy(file, data)
				closeErr := file.Close()
				if err != nil {
					return err
				}
				return closeErr
			},
			rename: rename, remove: files.Remove, close: func() { files.Close(); client.Close(); cleanup() },
		}, nil
	}
	connections, cancel := context.WithCancel(ctx)
	var cfg *tls.Config
	first := true
	dial := func(network, address string) (net.Conn, error) {
		conn, err := (&net.Dialer{Timeout: 12 * time.Second}).DialContext(connections, network, address)
		if err != nil {
			return nil, err
		}
		context.AfterFunc(connections, func() { conn.Close() })
		if err := conn.SetDeadline(time.Now().Add(60 * time.Second)); err != nil {
			conn.Close()
			return nil, err
		}
		control := first
		first = false
		if cfg != nil && (c.Implicit || !control) {
			return tls.Client(conn, cfg), nil
		}
		return conn, nil
	}
	opts := []ftp.DialOption{ftp.DialWithContext(connections), ftp.DialWithDialFunc(dial), ftp.DialWithTimeout(12 * time.Second)}
	if c.Scheme == "ftps" {
		cfg = &tls.Config{ServerName: c.Host, RootCAs: m.RootCAs, MinVersion: tls.VersionTLS12}
		if c.Implicit {
			opts = append(opts, ftp.DialWithTLS(cfg))
		} else {
			opts = append(opts, ftp.DialWithExplicitTLS(cfg))
		}
	}
	client, err := ftp.Dial(c.address(), opts...)
	if err != nil {
		cancel()
		return nil, err
	}
	if err := client.Login(c.Username, secret); err != nil {
		client.Quit()
		cancel()
		return nil, err
	}
	return &transfer{
		list: func(dir string) ([]r.Info, error) {
			entries, err := client.List(dir)
			if err != nil {
				return nil, err
			}
			var items []r.Info
			for _, entry := range entries {
				if entry.Type == ftp.EntryTypeLink {
					continue
				}
				items = append(items, r.Info{Name: entry.Name, Directory: entry.Type == ftp.EntryTypeFolder, Size: int64(entry.Size), Modified: entry.Time})
			}
			return items, nil
		},
		read: func(name string) (io.ReadCloser, error) {
			stream, err := client.Retr(name)
			var status *textproto.Error
			if errors.As(err, &status) && status.Code == 550 {
				return nil, r.ErrMissing
			}
			return stream, err
		},
		put: client.Stor, rename: client.Rename, remove: client.Delete, close: func() { client.Quit(); cancel() },
	}, nil
}
func version(data []byte) string { return fmt.Sprintf("%x", sha256.Sum256(data)) }
func (t *transfer) download(ctx context.Context, name string) ([]byte, error) {
	src, err := t.read(name)
	if err != nil {
		return nil, err
	}
	data, err := io.ReadAll(io.LimitReader(r.Reader{Context: ctx, Source: src}, (1<<30)+1))
	closeErr := src.Close()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err == nil {
		err = closeErr
	}
	if len(data) > 1<<30 {
		return nil, fmt.Errorf("远程文件过大")
	}
	return data, err
}
func (m *Remote) Open(ctx context.Context, u r.URI) (io.ReadCloser, r.Info, error) {
	c, name, err := m.resolve(u)
	if err != nil {
		return nil, r.Info{}, err
	}
	info := r.Info{URI: u, Name: m.Name(u)}
	if c.Scheme == "webdav" || c.Scheme == "webdavs" {
		resp, err := m.request(ctx, c, "GET", name, nil, r.Options{})
		if err != nil {
			return nil, info, err
		}
		info.Version = resp.Header.Get("ETag")
		info.Size = resp.ContentLength
		if info.Version == "" || strings.HasPrefix(info.Version, "W/") {
			defer resp.Body.Close()
			data, err := io.ReadAll(io.LimitReader(resp.Body, (1<<30)+1))
			if err != nil {
				return nil, info, err
			}
			if len(data) > 1<<30 {
				return nil, info, fmt.Errorf("远程文件过大")
			}
			info.Version = "sha256:" + version(data)
			return io.NopCloser(bytes.NewReader(data)), info, nil
		}
		return resp.Body, info, nil
	}
	t, err := m.dial(ctx, c)
	if err != nil {
		return nil, info, err
	}
	defer t.close()
	data, err := t.download(ctx, name)
	if err != nil {
		return nil, info, err
	}
	info.Version = version(data)
	info.Size = int64(len(data))
	return io.NopCloser(bytes.NewReader(data)), info, nil
}
func (m *Remote) Write(ctx context.Context, u r.URI, data io.Reader, opt r.Options) (r.Info, error) {
	c, name, err := m.resolve(u)
	if err != nil {
		return r.Info{}, err
	}
	// The connection may have been edited since the service resolved the URI.
	if err := opt.CheckKey(r.Key(c.Scheme, c.identity(name))); err != nil {
		return r.Info{}, err
	}
	if c.ReadOnly {
		return r.Info{}, r.ErrReadOnly
	}
	info := r.Info{URI: u, Name: m.Name(u)}
	if c.Scheme == "webdav" || c.Scheme == "webdavs" {
		if strings.HasPrefix(opt.Expected, "sha256:") {
			stream, current, err := m.Open(ctx, u)
			if errors.Is(err, r.ErrMissing) {
				return info, r.ErrConflict
			}
			if err != nil {
				return info, err
			}
			if err := stream.Close(); err != nil {
				return info, err
			}
			if current.Version != opt.Expected {
				return info, r.ErrConflict
			}
			opt.Expected = "*"
		}
		h := sha256.New()
		resp, err := m.request(ctx, c, "PUT", name, io.TeeReader(data, h), opt)
		if err != nil {
			return info, err
		}
		defer resp.Body.Close()
		info.Version = resp.Header.Get("ETag")
		if info.Version == "" || strings.HasPrefix(info.Version, "W/") {
			info.Version = fmt.Sprintf("sha256:%x", h.Sum(nil))
		}
		return info, nil
	}
	t, err := m.dial(ctx, c)
	if err != nil {
		return info, err
	}
	defer t.close()
	tmp := name + ".part-" + graph.NewID()
	success := false
	defer func() {
		if !success {
			t.remove(tmp)
		}
	}()
	h := sha256.New()
	if err := t.put(tmp, io.TeeReader(r.Reader{Context: ctx, Source: data}, h)); err != nil {
		return info, err
	}
	if opt.CreateOnly || opt.Expected != "" {
		old, err := t.download(ctx, name)
		if err != nil && !errors.Is(err, r.ErrMissing) {
			return info, err
		}
		if err == nil && opt.CreateOnly || opt.Expected != "" && (err != nil || version(old) != opt.Expected) {
			return info, r.ErrConflict
		}
	}
	if err := ctx.Err(); err != nil {
		return info, err
	}
	if err := t.rename(tmp, name); err != nil {
		return info, err
	}
	success = true
	info.Version = fmt.Sprintf("%x", h.Sum(nil))
	return info, nil
}
