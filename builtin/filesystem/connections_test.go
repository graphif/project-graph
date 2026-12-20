package filesystem_test

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"

	f "github.com/graphif/project-graph/builtin/filesystem"
	r "github.com/graphif/project-graph/internal/platform/resources"
	"github.com/zalando/go-keyring"
)

func TestConnectionEditAndRemove(t *testing.T) {
	keyring.MockInit()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	ctx := t.Context()
	dir := t.TempDir()
	filename := filepath.Join(dir, "connections.json")
	config, err := f.URI(filename)
	check(err)
	fs := new(r.Service)
	stop, err := f.Register(fs, dir)
	check(err)
	defer stop()
	remote := new(f.Remote)
	stopRemote, err := remote.Register(fs)
	check(err)
	defer stopRemote()
	c := f.Connection{Title: "work", Scheme: "webdavs", Host: "one.example", Port: 443, Username: "user"}
	u, err := remote.AddConnection(ctx, fs, config, c, "first-test-password")
	check(err)
	original, _ := remote.Connection(u)
	saved, err := fs.Lookup(u)
	check(err)
	c.Title = "工作室"
	edited, err := remote.SaveConnection(ctx, fs, config, original, c, "", false)
	check(err)
	current, ok := remote.Connection(edited)
	if !ok || edited != u || current.Title != c.Title || current.CredentialRef != original.CredentialRef {
		t.Fatal(current)
	}
	secret, err := f.Password(current)
	check(err)
	if secret != "first-test-password" {
		t.Fatal("credential not retained")
	}
	if err := remote.RemoveConnection(ctx, fs, config, original); !errors.Is(err, r.ErrConflict) {
		t.Fatal("stale delete", err)
	}
	if _, err := remote.SaveConnection(ctx, fs, config, original, c, "stale", false); !errors.Is(err, r.ErrConflict) {
		t.Fatal("stale edit", err)
	}
	_, err = remote.SaveConnection(ctx, fs, config, current, c, "second-test-password", false)
	check(err)
	if _, err = f.Password(original); !errors.Is(err, keyring.ErrNotFound) {
		t.Fatal("old credential was not removed", err)
	}
	data, err := os.ReadFile(filename)
	check(err)
	if bytes.Contains(data, []byte("test-password")) {
		t.Fatal("plaintext password in config")
	}
	current, _ = remote.Connection(u)
	c.Host = "two.example"
	_, err = remote.SaveConnection(ctx, fs, config, current, c, "", false)
	check(err)
	if _, err := f.Password(current); !errors.Is(err, keyring.ErrNotFound) {
		t.Fatal("credential retained on server change", err)
	}
	current, _ = remote.Connection(u)
	if current.CredentialRef != "" {
		t.Fatal("credential reused after server change")
	}
	staleTarget := r.Options{ExpectedKey: saved.Key}
	if _, err := fs.Write(ctx, u, bytes.NewReader(nil), staleTarget); err == nil || err.Error() != "保存位置已改变，请重新选择目标文件" {
		t.Fatal("redirected file write", err)
	}
	_, err = remote.SaveConnection(ctx, fs, config, current, c, "clear-test-password", false)
	check(err)
	current, _ = remote.Connection(u)
	_, err = remote.SaveConnection(ctx, fs, config, current, c, "", true)
	check(err)
	if _, err := f.Password(current); !errors.Is(err, keyring.ErrNotFound) {
		t.Fatal("forgotten credential retained", err)
	}
	current, _ = remote.Connection(u)
	_, err = remote.SaveConnection(ctx, fs, config, current, c, "delete-test-password", false)
	check(err)
	current, _ = remote.Connection(u)
	check(remote.RemoveConnection(ctx, fs, config, current))
	if _, err := f.Password(current); !errors.Is(err, keyring.ErrNotFound) {
		t.Fatal("deleted credential retained", err)
	}
	if _, ok := remote.Connection(u); ok {
		t.Fatal("deleted connection retained")
	}
}
