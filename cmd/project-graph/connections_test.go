package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/pem"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/graphif/project-graph/internal/base"
	p "github.com/graphif/project-graph/internal/platform"
	"github.com/graphif/project-graph/internal/testserver"
	"golang.org/x/crypto/ssh"
)

func TestImportSSHConnection(t *testing.T) {
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	home, dir := t.TempDir(), t.TempDir()
	app, err := newDesktop(dir)
	check(err)
	win, release, err := app.window()
	check(err)
	defer release()
	win.Setup.NewRemote = func(parent *mygo.Window, panel ui.Element, added func(base.URI), dismiss func()) {
		app.remoteForm(parent, panel, home, added, dismiss)
	}
	tt := ui.NewTester(win.Show, 1024, 680)
	defer tt.Close()
	tt.SetReduceMotion(true)
	wait := func(label string) {
		t.Helper()
		deadline := time.Now().Add(5 * time.Second)
		for !tt.HasText(label) {
			tt.Frame()
			if time.Now().After(deadline) {
				t.Fatalf("waiting for %q: %v", label, tt.Texts())
			}
		}
	}
	win.Execute(p.Action{Command: "prg:file.location"})
	wait("尚未保存远程连接")
	tt.Advance(time.Second)
	check(tt.Click("添加远程"))
	tt.Advance(time.Second)
	tt.Type("原有草稿")
	check(tt.Click("从 .ssh/config 导入"))
	wait("未找到 ~/.ssh/config")
	tt.Key(0, ui.KeyEscape)
	tt.Advance(time.Second)
	check(tt.Focus("远程连接名称"))
	if tt.TextInputState().Text != "原有草稿" {
		t.Fatal("cancel lost draft", tt.TextInputState())
	}
	folder := filepath.Join(home, ".ssh")
	check(os.Mkdir(folder, 0700))
	identity := filepath.Join(folder, "test identity")
	pub, key, err := ed25519.GenerateKey(rand.Reader)
	check(err)
	allowed, err := ssh.NewPublicKey(pub)
	check(err)
	host, port, known := testserver.SFTPWithKey(t, allowed)
	block, err := ssh.MarshalPrivateKey(key, "test")
	check(err)
	check(os.WriteFile(identity, pem.EncodeToMemory(block), 0600))
	config := fmt.Sprintf(`Host studio
  HostName %s
  Port %d
  User artist
  IdentityFile "~/.ssh/test identity"
  UserKnownHostsFile "%s"
Host bastion
  ProxyJump gateway
Host workshop
  HostName unused.example.org
`, host, port, filepath.ToSlash(known))
	check(os.WriteFile(filepath.Join(folder, "config"), []byte(config), 0600))
	check(tt.Click("从 .ssh/config 导入"))
	wait("workshop")
	check(tt.Click("bastion"))
	wait("依赖代理或跳板机")
	check(tt.Click("搜索 SSH 主机"))
	tt.Type("ARTIST")
	tt.Frame()
	if tt.HasExactText("workshop") || !tt.HasExactText("studio") {
		t.Fatal("filter", tt.Texts())
	}
	check(tt.Click("studio"))
	check(tt.Click("导入"))
	wait("密钥口令")
	for field, want := range map[string]string{"远程连接名称": "studio", "服务器地址": host, "登录用户名": "artist", "SSH 身份文件": identity, "已知主机文件": known} {
		check(tt.Focus(field))
		if tt.TextInputState().Text != want {
			t.Fatalf("%s: %v", field, tt.TextInputState())
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "connections.json")); !os.IsNotExist(err) {
		t.Fatal("premature save", err)
	}
	check(os.WriteFile(identity, []byte("invalid test key"), 0600))
	check(tt.Click("保存连接"))
	wait("无法加载 SSH 身份文件")
	if _, err := os.Stat(filepath.Join(dir, "connections.json")); !os.IsNotExist(err) {
		t.Fatal("invalid profile persisted", err)
	}
	check(os.WriteFile(identity, pem.EncodeToMemory(block), 0600))
	tt.Advance(time.Second)
	check(tt.Click("保存连接"))
	wait("文件夹为空")
	again, err := newDesktop(dir)
	check(err)
	c := again.remote.Connections["studio"]
	if c.Host != host || c.Port != port || c.IdentityFile != identity || c.Username != "artist" || c.Scheme != "sftp" || c.KnownHosts != known || c.CredentialRef != "" {
		t.Fatal(c)
	}
	places := again.documents.Resources.Locations()
	if len(places) != 1 {
		t.Fatal(places)
	}
	_, err = again.documents.Resources.List(t.Context(), places[0].Root)
	check(err)
	if writes := tt.OwnedWrites(); len(writes) > 0 {
		t.Fatalf("workbench or remote dialog wrote during render: %v", writes)
	}
}
