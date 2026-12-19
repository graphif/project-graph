package filesystem_test

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	f "github.com/graphif/project-graph/builtin/filesystem"
	"github.com/graphif/project-graph/internal/base"
	r "github.com/graphif/project-graph/internal/platform/resources"
)

func TestFTP(t *testing.T) {
	for _, mode := range []string{"plain", "implicit", "explicit"} {
		t.Run(mode, func(t *testing.T) { testTransfer(t, mode) })
	}
}
func testTransfer(t *testing.T, mode string) {
	seed := httptest.NewTLSServer(http.NotFoundHandler())
	defer seed.Close()
	config := &tls.Config{Certificates: seed.TLS.Certificates, MinVersion: tls.VersionTLS12}
	pool := x509.NewCertPool()
	pool.AddCert(seed.Certificate())
	protocol := "ftp"
	if mode != "plain" {
		protocol = "ftps"
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	files := map[string][]byte{}
	blocked := make(chan struct{})
	release := make(chan struct{})
	defer close(release)
	var mu sync.Mutex
	serve := func(c net.Conn) {
		defer c.Close()
		if mode == "implicit" {
			c = tls.Server(c, config)
		}
		c.SetDeadline(time.Now().Add(5 * time.Second))
		var data net.Listener
		var old string
		defer func() {
			if data != nil {
				data.Close()
			}
		}()
		reply := func(s string) { fmt.Fprint(c, s+"\r\n") }
		reply("220 Ready")
		input := bufio.NewScanner(c)
		for input.Scan() {
			cmd, arg, _ := strings.Cut(input.Text(), " ")
			switch cmd {
			case "AUTH":
				if mode != "explicit" || arg != "TLS" {
					reply("502 Unknown")
					return
				}
				reply("234 Proceed")
				c = tls.Server(c, config)
				input = bufio.NewScanner(c)
			case "PBSZ", "PROT":
				reply("200 Protected")
			case "USER":
				reply("331 Need password")
			case "PASS":
				reply("230 Ready")
			case "TYPE", "OPTS":
				reply("200 OK")
			case "FEAT":
				reply("211 No features")
			case "EPSV":
				var err error
				data, err = net.Listen("tcp", "127.0.0.1:0")
				if err != nil {
					return
				}
				reply(fmt.Sprintf("229 Entering Extended Passive Mode (|||%d|)", data.Addr().(*net.TCPAddr).Port))
			case "STOR", "RETR", "LIST":
				stream, err := data.Accept()
				if err != nil {
					return
				}
				data.Close()
				data = nil
				if cmd == "RETR" && arg == "/blocked.prg" {
					reply("150 Data")
					close(blocked)
					<-release
					stream.Close()
					return
				}
				mu.Lock()
				contents, exists := files[arg]
				mu.Unlock()
				if cmd == "RETR" && !exists {
					stream.Close()
					reply("550 Missing")
					continue
				}
				reply("150 Data")
				if mode != "plain" {
					stream = tls.Server(stream, config)
				}
				if cmd == "LIST" {
					fmt.Fprint(stream, "-rw-r--r-- 1 test test 3 Jan 17 12:30 test.prg\r\n")
				} else if cmd == "STOR" {
					raw, err := io.ReadAll(stream)
					if err != nil {
						stream.Close()
						return
					}
					mu.Lock()
					files[arg] = raw
					mu.Unlock()
				} else {
					stream.Write(contents)
				}
				stream.Close()
				reply("226 Done")
			case "RNFR":
				old = arg
				reply("350 Next")
			case "RNTO":
				mu.Lock()
				files[arg] = files[old]
				delete(files, old)
				mu.Unlock()
				reply("250 OK")
			case "DELE":
				mu.Lock()
				delete(files, arg)
				mu.Unlock()
				reply("250 OK")
			case "QUIT":
				reply("221 Bye")
				return
			default:
				reply("502 Unknown")
			}
		}
	}
	go func() {
		for {
			c, err := listener.Accept()
			if err != nil {
				return
			}
			go serve(c)
		}
	}()
	remote := &f.Remote{RootCAs: pool, Connections: map[string]f.Connection{"local": {Host: "127.0.0.1", Port: listener.Addr().(*net.TCPAddr).Port, Scheme: protocol, Implicit: mode == "implicit", Username: "test"}}}
	fs := new(r.Service)
	stop, err := remote.Register(fs)
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	u, _ := base.ParseURI(protocol + "://local/test.prg")
	items, err := fs.List(t.Context(), fs.Locations()[0].Root)
	if err != nil || len(items) != 1 || items[0].URI != u {
		t.Fatal("listing", items, err)
	}
	one, err := fs.Write(t.Context(), u, bytes.NewBufferString("one"), r.Options{CreateOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fs.Write(t.Context(), u, bytes.NewBufferString("two"), r.Options{Expected: one.Version}); err != nil {
		t.Fatal(err)
	}
	if _, err := fs.Write(t.Context(), u, bytes.NewBufferString("late"), r.Options{Expected: one.Version}); !errors.Is(err, r.ErrConflict) {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	stalled, _ := base.ParseURI(protocol + "://local/blocked.prg")
	done := make(chan error, 1)
	go func() { _, _, err := fs.Open(ctx, stalled); done <- err }()
	select {
	case <-blocked:
		cancel()
	case err := <-done:
		t.Fatal(err)
	case <-time.After(5 * time.Second):
		t.Fatal("data connection stalled before retrieval")
	}
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("read succeeded after cancellation")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("data connection ignored cancellation")
	}
	reader, _, err := fs.Open(t.Context(), u)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	if got, err := io.ReadAll(reader); err != nil || string(got) != "two" {
		t.Fatal(err, string(got))
	}
	mu.Lock()
	defer mu.Unlock()
	if len(files) != 1 || string(files["/test.prg"]) != "two" {
		t.Fatal(files)
	}
}
