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
	"time"

	"github.com/graphif/project-graph/internal/graph"
	r "github.com/graphif/project-graph/internal/platform/resources"
	"github.com/jlaffaye/ftp"
	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"
)

type transfer struct {
	read   func(string) (io.ReadCloser, error)
	put    func(string, io.Reader) error
	rename func(string, string) error
	remove func(string) error
	close  func()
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
		conn, err := (&net.Dialer{Timeout: 12 * time.Second}).DialContext(ctx, "tcp", c.address())
		if err != nil {
			return nil, err
		}
		stop := context.AfterFunc(ctx, func() { conn.Close() })
		cleanup := func() { stop(); conn.Close() }
		conn.SetDeadline(time.Now().Add(60 * time.Second))
		sshConn, channels, requests, err := ssh.NewClientConn(conn, c.address(), &ssh.ClientConfig{User: c.Username, Auth: []ssh.AuthMethod{ssh.Password(secret)}, HostKeyCallback: verify})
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
	opts := []ftp.DialOption{ftp.DialWithContext(ctx), ftp.DialWithTimeout(12 * time.Second)}
	if c.Scheme == "ftps" {
		cfg := &tls.Config{ServerName: c.Host, MinVersion: tls.VersionTLS12}
		if c.Implicit {
			opts = append(opts, ftp.DialWithTLS(cfg))
		} else {
			opts = append(opts, ftp.DialWithExplicitTLS(cfg))
		}
	}
	client, err := ftp.Dial(c.address(), opts...)
	if err != nil {
		return nil, err
	}
	if err := client.Login(c.Username, secret); err != nil {
		client.Quit()
		return nil, err
	}
	return &transfer{
		read: func(name string) (io.ReadCloser, error) {
			stream, err := client.Retr(name)
			var status *textproto.Error
			if errors.As(err, &status) && status.Code == 550 {
				return nil, r.ErrMissing
			}
			return stream, err
		},
		put: client.Stor, rename: client.Rename, remove: client.Delete, close: func() { client.Quit() },
	}, nil
}
func version(data []byte) string { return fmt.Sprintf("%x", sha256.Sum256(data)) }
func (t *transfer) download(ctx context.Context, name string) ([]byte, error) {
	src, err := t.read(name)
	if err != nil {
		return nil, err
	}
	defer src.Close()
	data, err := io.ReadAll(io.LimitReader(r.Reader{Context: ctx, Source: src}, (1<<30)+1))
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
		resp, err := m.request(ctx, c, name, nil, r.Options{})
		if err != nil {
			return nil, info, err
		}
		info.Version = resp.Header.Get("ETag")
		info.Size = resp.ContentLength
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
	if c.ReadOnly {
		return r.Info{}, r.ErrReadOnly
	}
	info := r.Info{URI: u, Name: m.Name(u)}
	if c.Scheme == "webdav" || c.Scheme == "webdavs" {
		resp, err := m.request(ctx, c, name, data, opt)
		if err != nil {
			return info, err
		}
		defer resp.Body.Close()
		info.Version = resp.Header.Get("ETag")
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
