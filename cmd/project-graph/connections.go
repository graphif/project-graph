package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/graphif/project-graph/builtin/filesystem"
	"github.com/graphif/project-graph/internal/base"
	w "github.com/graphif/project-graph/internal/workbench"
	m "github.com/graphif/project-graph/internal/workbench/menus"
)

func (a *desktop) remoteDialog(parent *mygo.Window, panel ui.Element, added func(base.URI, error), dismiss func()) {
	home, _ := os.UserHomeDir()
	a.remoteForm(parent, panel, home, filesystem.Connection{}, added, dismiss)
}

func (a *desktop) manageRemote(root base.URI) w.RemoteActions {
	previous, ok := a.remote.Connection(root)
	if !ok {
		return w.RemoteActions{}
	}
	return w.RemoteActions{
		Edit: func(parent *mygo.Window, panel ui.Element, saved func(base.URI, error), dismiss func()) {
			home, _ := os.UserHomeDir()
			a.remoteForm(parent, panel, home, previous, saved, dismiss)
		},
		Delete: func(ctx context.Context) error {
			config, err := filesystem.URI(filepath.Join(a.dir, "connections.json"))
			if err != nil {
				return err
			}
			return a.remote.RemoveConnection(ctx, a.documents.Resources, config, previous)
		},
	}
}

func (a *desktop) remoteForm(parent *mygo.Window, panel ui.Element, home string, previous filesystem.Connection, saved func(base.URI, error), dismiss func()) {
	heading := "添加远程连接"
	initial := previous
	if previous.ID == "" {
		initial.Scheme, initial.Port = "sftp", 22
	} else {
		heading = "编辑远程连接"
		if initial.Title == "" {
			initial.Title = initial.ID
		}
	}
	if initial.Root == "" {
		initial.Root = "/"
	}
	if initial.KnownHosts == "" && home != "" {
		initial.KnownHosts = filepath.Join(home, ".ssh", "known_hosts")
	}
	panel.Label(heading).Style(s.Width(520), s.MaxHeight(s.Percent(94)))
	ctx := ui.Current()
	life, cancel := context.WithCancel(context.Background())
	ui.OnCleanup(cancel)
	title, host, user, secret := ui.NewSignal(initial.Title), ui.NewSignal(initial.Host), ui.NewSignal(initial.Username), ui.NewSignal("")
	protocols := []string{"SFTP", "WebDAVS", "WebDAV", "FTPS", "FTP"}
	protocolName := strings.ToUpper(initial.Scheme)
	for _, name := range protocols {
		if strings.EqualFold(name, initial.Scheme) {
			protocolName = name
			break
		}
	}
	protocol := ui.NewSignal(protocolName)
	port := ui.NewSignal(float64(initial.Port))
	defaults := map[string]float64{"SFTP": 22, "WebDAVS": 443, "WebDAV": 80, "FTPS": 21, "FTP": 21}
	root := ui.NewSignal(initial.Root)
	identity, known := ui.NewSignal(initial.IdentityFile), ui.NewSignal(initial.KnownHosts)
	passphrase := ui.NewSignal("")
	readonly, implicit := ui.NewSignal(initial.ReadOnly), ui.NewSignal(initial.Implicit)
	forget := ui.NewSignal(false)
	defaultPort := func() float64 {
		scheme := protocol.Get()
		if scheme == "FTPS" && implicit.Get() {
			return 990
		}
		return defaults[scheme]
	}
	lastPort := defaults[protocolName]
	if initial.Implicit && initial.Scheme == "ftps" {
		lastPort = 990
	}
	ui.Watch(defaultPort, func(next, _ float64) {
		if port.Peek() == lastPort {
			port.Set(next)
		}
		lastPort = next
	})
	problem := ui.NewSignal("")
	busy, importing := ui.NewSignal(false), ui.NewSignal(false)
	ui.Row().Style(s.Align(s.Center), s.Gap(12)).Children(func() {
		ui.Icon(m.Icon("server"))
		ui.Text(heading).Style(s.FontSize(17), s.FontWeight(s.Bold))
		ui.Spacer()
		ui.Button("从 .ssh/config 导入").Disabled(busy).OnClick(func() {
			if home == "" {
				problem.Set("无法定位当前用户的主目录")
				return
			}
			importing.Set(true)
		})
	})
	ui.Dialog(importing, func(dialog ui.Element) {
		sshHostPicker(dialog, home, func(c filesystem.Connection) {
			protocol.Set("SFTP")
			lastPort = defaults["SFTP"]
			port.Set(float64(c.Port))
			title.Set(c.Title)
			host.Set(c.Host)
			user.Set(c.Username)
			root.Set(c.Root)
			known.Set(c.KnownHosts)
			identity.Set(c.IdentityFile)
			secret.Set("")
			passphrase.Set("")
			forget.Set(false)
			problem.Set("")
			importing.Set(false)
		}, func() { importing.Set(false) })
	})
	fileField := func(label, caption string, value *ui.Signal[string]) {
		ui.Field(label, func() {
			ui.Row().Style(s.Gap(6)).Children(func() {
				ui.TextInput(value).Label(caption).Style(s.Grow(1), s.MinWidth(0))
				ui.Button("选择").Label("选择" + caption).OnClick(func() {
					go func() {
						names, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Title: "选择" + caption, Parent: parent})
						ctx.Post(func() {
							if life.Err() != nil {
								return
							}
							if err != nil {
								problem.Set(err.Error())
							} else if len(names) > 0 {
								value.Set(names[0])
							}
						})
					}()
				})
			})
		})
	}
	withIdentity := func() bool { return protocol.Get() == "SFTP" && strings.TrimSpace(identity.Get()) != "" }
	draft := func() filesystem.Connection {
		c := filesystem.Connection{Title: title.Get(), Scheme: strings.ToLower(protocol.Get()), Host: strings.TrimSpace(host.Get()), Port: int(port.Get()), Root: root.Get(), Username: user.Get(), ReadOnly: readonly.Get()}
		if c.Scheme == "sftp" {
			c.KnownHosts = strings.TrimSpace(known.Get())
			c.IdentityFile = strings.TrimSpace(identity.Get())
		}
		if c.Scheme == "ftps" {
			c.Implicit = implicit.Get()
		}
		return c
	}
	secretHint := func() string {
		if previous.CredentialRef == "" {
			return "可选"
		}
		if !previous.SameLogin(draft()) {
			return "登录信息已变更，请重新填写"
		}
		if forget.Get() {
			return "保存时清除已存凭据"
		}
		return "留空沿用已存凭据"
	}
	ui.ScrollView().Style(s.MinHeight(0), s.Padding(4, 8)).Children(func() {
		ui.Form(func() {
			ui.Field("连接名称", func() { ui.TextInput(title).Label("远程连接名称").Focus() })
			ui.Field("协议", func() {
				ui.Select(protocol, protocols).Label("连接协议")
			})
			ui.Field("服务器", func() { ui.TextInput(host).Placeholder("主机名或 IP").Label("服务器地址") })
			ui.Field("端口", func() { ui.NumberInput(port, 1, 65535, 1).Label("端口") })
			ui.Field("远程目录", func() { ui.TextInput(root).Label("远程目录") })
			ui.Field("用户名", func() { ui.TextInput(user).Label("登录用户名") })
			ui.Show(func() bool { return protocol.Get() == "SFTP" }, func() {
				fileField("身份文件", "SSH 身份文件", identity)
				fileField("已知主机", "已知主机文件", known)
			})
			ui.Show(withIdentity, func() {
				ui.Field("密钥口令", func() { ui.TextInput(passphrase).Password(true).Placeholder(secretHint).Label("密钥口令") })
			}, func() {
				ui.Field("密码", func() { ui.TextInput(secret).Password(true).Placeholder(secretHint).Label("密码") })
			})
			if previous.CredentialRef != "" {
				ui.Show(func() bool { return previous.SameLogin(draft()) && secret.Get() == "" && passphrase.Get() == "" }, func() {
					ui.Field("清除凭据", func() { ui.Switch(forget, "").Label("清除已存凭据") })
				})
			}
			ui.Show(func() bool { return protocol.Get() == "FTPS" }, func() { ui.Field("隐式 TLS", func() { ui.Switch(implicit, "") }) })
			ui.Field("只读", func() { ui.Switch(readonly, "").Label("只读连接") })
		}).Disabled(busy)
	})
	ui.Show(func() bool { return problem.Get() != "" }, func() { ui.Text(problem).Style(s.TextColor(s.Palette.Danger)) })
	ui.Divider()
	ui.Row().Style(s.Gap(8), s.Justify(s.End), s.Align(s.Center)).Children(func() {
		ui.Show(busy, func() { ui.Spinner().Label("正在保存连接") })
		ui.Button("取消").OnClick(dismiss)
		ui.PrimaryButton("保存连接").Disabled(func() bool {
			return busy.Get() || strings.TrimSpace(title.Get()) == "" || strings.TrimSpace(host.Get()) == ""
		}).OnClick(func() {
			c := draft()
			forgetPassword := forget.Peek()
			password := secret.Peek()
			if c.IdentityFile != "" {
				password = passphrase.Peek()
			}
			busy.Set(true)
			go func() {
				uri, err := a.storeConnection(life, previous, c, password, forgetPassword)
				ctx.Post(func() {
					if life.Err() != nil {
						return
					}
					busy.Set(false)
					if err != nil && uri.Scheme() == "" {
						problem.Set(err.Error())
						return
					}
					saved(uri, err)
				})
			}()
		})
	})
}

func sshHostPicker(panel ui.Element, home string, apply func(filesystem.Connection), cancel func()) {
	panel.Label("导入 SSH 主机").Style(s.Width(660), s.Height(456), s.MaxHeight(s.Percent(92)), s.MaxWidth(s.Percent(94)))
	ui.Text("从 .ssh/config 导入").Style(s.FontSize(17), s.FontWeight(s.Bold))
	query, selected := ui.NewSignal(""), ui.NewSignal("")
	chosen := ui.NewSignal(filesystem.SSHProfile{})
	choose := func(profile filesystem.SSHProfile) {
		if profile.Title != "" && profile.Problem == "" {
			apply(profile.Connection)
		}
	}
	ui.SearchField(query).Placeholder("搜索主机别名、服务器或用户名").OnSubmit(func() { choose(chosen.Peek()) }).Label("搜索 SSH 主机").Focus()
	ui.Errored(func(err error, reset func()) {
		ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(10)).Children(func() {
			ui.Text(err.Error()).Style(s.TextColor(s.Palette.Danger))
			ui.Button("重新读取").OnClick(reset)
		})
	}, func() {
		ui.Loading(func() { ui.Spinner().Label("正在读取 SSH 配置").Style(s.Margin(20)) }, func() {
			profiles := ui.NewAsync(func() string { return filepath.Join(home, ".ssh", "config") }, func(ctx context.Context, filename string) ([]filesystem.SSHProfile, error) {
				entries, err := filesystem.ReadSSHProfiles(ctx, home, filename)
				if errors.Is(err, os.ErrNotExist) {
					return nil, fmt.Errorf("未找到 ~/.ssh/config")
				}
				return entries, err
			})
			rows := ui.NewMemoFunc(func() []filesystem.SSHProfile {
				filter := strings.ToLower(strings.TrimSpace(query.Get()))
				var matches []filesystem.SSHProfile
				for _, entry := range profiles.Get() {
					if strings.Contains(strings.ToLower(entry.Title+" "+entry.Host+" "+entry.Username), filter) {
						matches = append(matches, entry)
					}
				}
				return matches
			}, nil)
			ui.WatchFunc(rows.Get, func(items, _ []filesystem.SSHProfile) {
				if len(items) == 1 {
					selected.Set(items[0].Title)
				}
			}, nil)
			ui.Watch(func() filesystem.SSHProfile {
				id, items := selected.Get(), rows.Get()
				for _, entry := range items {
					if entry.Title == id {
						return entry
					}
				}
				return filesystem.SSHProfile{}
			}, func(next, _ filesystem.SSHProfile) { chosen.Set(next) })
			columns := []ui.TableColumn{{Title: "主机别名", Width: 156}, {Title: "服务器", MinWidth: 152}, {Title: "端口", Width: 74}, {Title: "用户名", Width: 126}}
			alias := func(entry filesystem.SSHProfile) string { return entry.Title }
			ui.Table(rows, alias, columns, func(entry filesystem.SSHProfile, col int) {
				value := []string{entry.Title, entry.Host, strconv.Itoa(entry.Port), entry.Username}[col]
				cell := ui.Text(value).Style(s.NoWrap(true))
				if entry.Problem != "" {
					cell.Style(s.TextColor(s.Palette.TextMuted)).Tooltip(entry.Problem)
				}
			}).RowLabel(alias).Select(selected).OnActivate(choose).Label("SSH 主机").Style(s.Grow(1), s.MinHeight(0))
			ui.Show(func() bool { return len(rows.Get()) == 0 }, func() {
				ui.Text(func() string {
					if len(profiles.Get()) == 0 {
						return "配置中没有可导入的具体 Host 别名"
					}
					return "没有匹配的主机"
				}).Style(s.TextColor(s.Palette.TextMuted))
			})
		})
	})
	ui.Show(func() bool { return chosen.Get().Problem != "" }, func() {
		ui.Text(func() string { return chosen.Get().Problem }).Style(s.TextColor(s.Palette.Danger))
	})
	ui.Divider()
	ui.Row().Style(s.Gap(8), s.Justify(s.End)).Children(func() {
		ui.Button("取消").OnClick(cancel)
		ui.PrimaryButton("导入").Disabled(func() bool {
			return chosen.Get().Title == "" || chosen.Get().Problem != ""
		}).OnClick(func() { choose(chosen.Peek()) })
	})
}

func (a *desktop) saveConnection(ctx context.Context, c filesystem.Connection, password string) (base.URI, error) {
	return a.storeConnection(ctx, filesystem.Connection{}, c, password, false)
}

func (a *desktop) storeConnection(ctx context.Context, previous, c filesystem.Connection, password string, forget bool) (base.URI, error) {
	if err := os.MkdirAll(a.dir, 0700); err != nil {
		return base.URI{}, err
	}
	config, err := filesystem.URI(filepath.Join(a.dir, "connections.json"))
	if err != nil {
		return base.URI{}, err
	}
	return a.remote.SaveConnection(ctx, a.documents.Resources, config, previous, c, password, forget)
}
