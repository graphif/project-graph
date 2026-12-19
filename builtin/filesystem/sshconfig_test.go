package filesystem_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	f "github.com/graphif/project-graph/builtin/filesystem"
)

func TestSSHProfiles(t *testing.T) {
	home := t.TempDir()
	ssh := filepath.Join(home, ".ssh")
	if err := os.MkdirAll(filepath.Join(ssh, "config.d"), 0700); err != nil {
		t.Fatal(err)
	}
	write := func(name, body string) string {
		t.Helper()
		file := filepath.Join(ssh, name)
		if err := os.WriteFile(file, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
		return file
	}
	write("config.d/01.conf", `Host studio mirror
  HostName = %h.example.org
  User 设计
  Port=2022
  IdentityFile "~/.ssh/team keys/%r-%h-%p"
  UserKnownHostsFile %d/.ssh/known_%n  # custom
Host other
  HostName 2001:db8::2
`)
	write("config.d/02.conf", `Host STUDIO
  Port 44
`)
	write("common", `User guest
Host outside
  User unrelated
`)
	file := write("config", "\ufeff"+`Include config.d/*.conf missing.conf
Host other
  Include common
  Port 2223
Host *.invalid !skip.invalid
  User named
Host skip.invalid a.invalid
Host bad
  Port 65536
Host proxy
  ProxyJump studio
Match exec "ignored"
  User ignored
Host *
  User default
  Port 22
`)
	profiles, err := f.ReadSSHProfiles(t.Context(), home, file)
	if err != nil {
		t.Fatal(err)
	}
	if len(profiles) != 7 {
		t.Fatalf("unexpected aliases: %+v", profiles)
	}
	for i, alias := range []string{"studio", "mirror"} {
		p := profiles[i]
		if p.Title != alias || p.Scheme != "sftp" || p.Host != alias+".example.org" || p.Port != 2022 || p.Username != "设计" || p.Problem != "" || p.Root != "/" {
			t.Fatal(p)
		}
		if p.IdentityFile != filepath.Join(ssh, "team keys", "设计-"+p.Host+"-2022") || p.KnownHosts != filepath.Join(ssh, "known_"+alias) {
			t.Fatal(p)
		}
	}
	if p := profiles[2]; p.Host != "2001:db8::2" || p.Username != "guest" || p.Port != 2223 {
		t.Fatal(p)
	}
	if profiles[3].Username != "default" || profiles[4].Username != "named" || profiles[3].KnownHosts != filepath.Join(ssh, "known_hosts") {
		t.Fatal(profiles[3:5])
	}
	if !strings.Contains(profiles[5].Problem, "端口") || !strings.Contains(profiles[6].Problem, "跳板机") {
		t.Fatal(profiles[5:])
	}
}

func TestSSHProfileErrors(t *testing.T) {
	home := t.TempDir()
	if err := os.Mkdir(filepath.Join(home, ".ssh"), 0700); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(home, ".ssh", "config")
	if _, err := f.ReadSSHProfiles(t.Context(), home, file); !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := f.ReadSSHProfiles(ctx, home, file); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	for _, content := range []string{"# empty\nHost * !hidden\n", "Host foo\nUser \"broken", "Include config", "Host\nUser bad"} {
		if err := os.WriteFile(file, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
		items, err := f.ReadSSHProfiles(t.Context(), home, file)
		if len(items) != 0 || (err == nil) != strings.HasPrefix(content, "#") {
			t.Errorf("%q: %v, %v", content, items, err)
		}
	}
}
