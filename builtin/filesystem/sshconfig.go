package filesystem

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/user"
	"path"
	"path/filepath"
	"strconv"
	"strings"
)

type SSHProfile struct {
	Connection
	Problem string
}

type sshBlock struct {
	parent   *sshBlock
	patterns []string
	options  map[string]string
}

type sshConfig struct {
	home      string
	username  string
	blocks    []*sshBlock
	aliases   []string
	seen      map[string]bool
	remaining int64
	files     int
}

// ReadSSHProfiles resolves concrete aliases without invoking a shell or running Match exec.
func ReadSSHProfiles(ctx context.Context, home, filename string) ([]SSHProfile, error) {
	config := sshConfig{home: home, username: filepath.Base(home), seen: map[string]bool{}, remaining: 4 << 20}
	if account, err := user.Current(); err == nil && account.Username != "" {
		config.username = filepath.Base(account.Username)
	}
	if err := config.read(ctx, filename, nil, 0); err != nil {
		return nil, err
	}
	var result []SSHProfile
	for _, alias := range config.aliases {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		result = append(result, config.profile(alias))
	}
	return result, nil
}

func sshFields(line string) ([]string, error) {
	var tokens []string
	var word strings.Builder
	quoted := false
	started := false
	push := func() {
		if started {
			tokens = append(tokens, word.String())
			word.Reset()
			started = false
		}
	}
	for i := 0; i < len(line); i++ {
		ch := line[i]
		if !quoted && ch == '#' && !started {
			break
		}
		if ch == '"' {
			quoted = !quoted
			started = true
			continue
		}
		if !quoted && (ch == ' ' || ch == '\t' || ch == '\r') {
			push()
			continue
		}
		if ch == '=' && !quoted && (len(tokens) == 0 || len(tokens) == 1 && !started) {
			push()
			continue
		}
		if ch == '\\' && i+1 < len(line) && (line[i+1] == '"' || line[i+1] == ' ' || line[i+1] == '#') {
			i++
			ch = line[i]
		}
		started = true
		word.WriteByte(ch)
	}
	if quoted {
		return nil, fmt.Errorf("引号未闭合")
	}
	push()
	return tokens, nil
}
func sshPath(name, home, base string) string {
	switch {
	case name == "~":
		return home
	case strings.HasPrefix(name, "~/") || strings.HasPrefix(name, "~\\"):
		return filepath.Join(home, name[2:])
	case filepath.IsAbs(name):
		return filepath.Clean(name)
	default:
		return filepath.Join(base, name)
	}
}
func (c *sshConfig) block(parent *sshBlock, patterns []string) *sshBlock {
	b := &sshBlock{parent: parent, patterns: patterns, options: make(map[string]string)}
	c.blocks = append(c.blocks, b)
	return b
}

func (c *sshConfig) read(ctx context.Context, filename string, scope *sshBlock, depth int) error {
	if depth > 16 || c.files >= 256 {
		return fmt.Errorf("SSH 配置包含过多文件或循环引用")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	f, err := os.Open(filename)
	if err != nil {
		return err
	}
	defer f.Close()
	stat, err := f.Stat()
	if err != nil {
		return err
	}
	c.remaining -= stat.Size()
	c.files++
	if !stat.Mode().IsRegular() || c.remaining < 0 {
		return fmt.Errorf("SSH 配置文件无效或超过 4 MiB")
	}
	active := c.block(scope, []string{"*"})
	lines := bufio.NewScanner(io.LimitReader(f, stat.Size()))
	for line := 1; lines.Scan(); line++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		tokens, err := sshFields(strings.TrimPrefix(lines.Text(), "\ufeff"))
		if err != nil {
			return fmt.Errorf("%s 第 %d 行: %w", filepath.Base(filename), line, err)
		}
		if len(tokens) == 0 {
			continue
		}
		key := strings.ToLower(tokens[0])
		if len(tokens) < 2 || tokens[1] == "" {
			return fmt.Errorf("%s 第 %d 行缺少配置值", filepath.Base(filename), line)
		}
		switch key {
		case "host", "match":
			active = c.block(scope, nil)
			if key == "host" {
				active.patterns = tokens[1:]
				for _, alias := range active.patterns {
					id := strings.ToLower(alias)
					if alias == "" || strings.HasPrefix(alias, "!") || strings.ContainsAny(alias, "*?") || c.seen[id] || scope != nil && !scope.matches(alias) {
						continue
					}
					c.aliases = append(c.aliases, alias)
					c.seen[id] = true
				}
			} else if len(tokens) == 2 && strings.EqualFold(tokens[1], "all") {
				active.patterns = []string{"*"}
			}
		case "include":
			if len(active.patterns) == 0 {
				continue
			}
			for _, item := range tokens[1:] {
				pattern := sshPath(item, c.home, filepath.Join(c.home, ".ssh"))
				names, err := filepath.Glob(pattern)
				if err != nil {
					return fmt.Errorf("SSH Include 路径无效: %w", err)
				}
				for _, name := range names {
					if err := c.read(ctx, name, active, depth+1); err != nil && !errors.Is(err, os.ErrNotExist) {
						return err
					}
				}
			}
			active = c.block(scope, active.patterns)
		case "hostname", "port", "user", "identityfile", "userknownhostsfile", "proxyjump", "proxycommand":
			opts := active.options
			if _, exists := opts[key]; !exists {
				opts[key] = tokens[1]
			}
		}
	}
	return lines.Err()
}
func (b *sshBlock) matches(alias string) bool {
	if b.parent != nil && !b.parent.matches(alias) {
		return false
	}
	found := false
	for _, pattern := range b.patterns {
		pattern, negated := strings.CutPrefix(pattern, "!")
		match, _ := path.Match(strings.ToLower(pattern), strings.ToLower(alias))
		if match && negated {
			return false
		}
		found = found || match
	}
	return found
}
func (c *sshConfig) profile(alias string) SSHProfile {
	options := map[string]string{}
	for _, block := range c.blocks {
		if block.matches(alias) {
			for key, value := range block.options {
				if _, ok := options[key]; !ok {
					options[key] = value
				}
			}
		}
	}
	host := options["hostname"]
	if host == "" {
		host = alias
	}
	host = strings.ReplaceAll(host, "%h", alias)
	user := options["user"]
	if user == "" {
		user = c.username
	}
	profile := SSHProfile{Connection: Connection{Title: alias, Host: host, Scheme: "sftp", Username: user, Port: 22, Root: "/", KnownHosts: filepath.Join(c.home, ".ssh", "known_hosts")}}
	if raw := options["port"]; raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > 65535 {
			profile.Problem = "端口无效，请在配置文件中修正"
			return profile
		}
		profile.Port = n
	}
	for _, key := range []string{"proxyjump", "proxycommand"} {
		if value := options[key]; value != "" && !strings.EqualFold(value, "none") {
			profile.Problem = "此主机依赖代理或跳板机，当前仅支持直连 SFTP"
			return profile
		}
	}
	expand := strings.NewReplacer("%%", "%", "%d", c.home, "%h", host, "%n", alias, "%p", strconv.Itoa(profile.Port), "%r", user, "%u", c.username)
	if name := options["identityfile"]; name != "" && !strings.EqualFold(name, "none") {
		profile.IdentityFile = sshPath(expand.Replace(name), c.home, c.home)
	}
	if name := options["userknownhostsfile"]; name != "" && !strings.EqualFold(name, "none") {
		profile.KnownHosts = sshPath(expand.Replace(name), c.home, c.home)
	}
	return profile
}
