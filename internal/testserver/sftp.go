package testserver

import (
	"crypto/ed25519"
	"crypto/rand"
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"
)

func SFTP(t testing.TB) (string, int, string) {
	t.Helper()
	_, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	key, err := ssh.NewSignerFromKey(private)
	if err != nil {
		t.Fatal(err)
	}
	config := &ssh.ServerConfig{NoClientAuth: true}
	config.AddHostKey(key)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	address := listener.Addr().String()
	host, p, _ := net.SplitHostPort(address)
	port, _ := strconv.Atoi(p)
	known := filepath.Join(t.TempDir(), "known_hosts")
	if err := os.WriteFile(known, []byte(knownhosts.Line([]string{address}, key.PublicKey())+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	files := sftp.InMemHandler()
	go func() {
		for {
			client, err := listener.Accept()
			if err != nil {
				return
			}
			go func() {
				defer client.Close()
				conn, channels, requests, err := ssh.NewServerConn(client, config)
				if err != nil {
					return
				}
				defer conn.Close()
				go ssh.DiscardRequests(requests)
				for channel := range channels {
					stream, requests, err := channel.Accept()
					if err != nil {
						return
					}
					go func() {
						for req := range requests {
							req.Reply(req.Type == "subsystem", nil)
						}
					}()
					server := sftp.NewRequestServer(stream, files)
					if err := server.Serve(); err != nil && err != io.EOF {
						return
					}
					server.Close()
				}
			}()
		}
	}()
	return host, port, known
}
