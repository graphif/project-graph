package filesystem_test

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"
	"sync"
	"testing"
	"time"

	f "github.com/graphif/project-graph/builtin/filesystem"
	"github.com/graphif/project-graph/internal/base"
	r "github.com/graphif/project-graph/internal/platform/resources"
)

func TestFTP(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	files := map[string][]byte{}
	var mu sync.Mutex
	serve := func(c net.Conn) {
		defer c.Close()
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
			case "STOR", "RETR":
				stream, err := data.Accept()
				if err != nil {
					return
				}
				data.Close()
				data = nil
				mu.Lock()
				contents, exists := files[arg]
				mu.Unlock()
				if cmd == "RETR" && !exists {
					stream.Close()
					reply("550 Missing")
					continue
				}
				reply("150 Data")
				if cmd == "STOR" {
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
	remote := &f.Remote{Connections: map[string]f.Connection{"local": {Host: "127.0.0.1", Port: listener.Addr().(*net.TCPAddr).Port, Scheme: "ftp", Username: "test"}}}
	fs := new(r.Service)
	stop, err := remote.Register(fs)
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	u, _ := base.ParseURI("ftp://local/test.prg")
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
	mu.Lock()
	defer mu.Unlock()
	if len(files) != 1 || string(files["/test.prg"]) != "two" {
		t.Fatal(files)
	}
}
