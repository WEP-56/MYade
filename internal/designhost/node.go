package designhost

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	vettaui "myade/design-vetta"
)

func nodeCmd(ctx context.Context, dir string, args ...string) (*exec.Cmd, error) {
	node, err := exec.LookPath("node")
	if err != nil {
		return nil, errors.New("设计画布需要本机 Node.js（建议 22.13+ 或 24），安装后重启 MYade")
	}
	cmd := exec.CommandContext(ctx, node, args...)
	cmd.Dir = dir
	// No user Node preload scripts or inherited agent credentials.
	for _, name := range []string{"PATH", "SystemRoot", "SYSTEMDRIVE", "LOCALAPPDATA", "APPDATA", "ProgramFiles", "ProgramFiles(x86)", "USERPROFILE", "HOMEDRIVE", "HOMEPATH", "HOME", "TEMP", "TMP", "TMPDIR", "LANG", "LC_ALL", "NUMBER_OF_PROCESSORS", "PROCESSOR_ARCHITECTURE", "PATHEXT", "COMSPEC", "HTTPS_PROXY", "HTTP_PROXY", "NO_PROXY", "NODE_EXTRA_CA_CERTS"} {
		if val, ok := os.LookupEnv(name); ok {
			cmd.Env = append(cmd.Env, name+"="+val)
		}
	}
	cmd.Env = append(cmd.Env, "NO_COLOR=1")
	cmd.WaitDelay = 2 * time.Second
	return cmd, nil
}

type boundedLog struct{ buf bytes.Buffer }

func (b *boundedLog) String() string { return b.buf.String() }

func (b *boundedLog) Write(p []byte) (int, error) {
	if spare := (32 << 10) - b.buf.Len(); spare > 0 {
		b.buf.Write(p[:min(spare, len(p))])
	}
	return len(p), nil
}
func run(cmd *exec.Cmd) ([]byte, error) {
	var stderr boundedLog
	var out bytes.Buffer
	cmd.Stderr = &stderr
	cmd.Stdout = &out
	cleanup, err := launch(cmd)
	if err != nil {
		return nil, err
	}
	defer cleanup()
	if err = cmd.Wait(); err != nil {
		return out.Bytes(), fmt.Errorf("%w: %s", err, strings.TrimSpace(stderr.String()))
	}
	return out.Bytes(), nil
}

// Only the embedded, lockfile-pinned engine is installed. Never invoke a
// shell, dependency scripts or the package manager inside a user project.
func (h *Host) ensureEngine(ctx context.Context) (string, error) {
	h.installMu.Lock()
	defer h.installMu.Unlock()
	template := vettaui.Engine()
	digest := sha256.New()
	if err := fs.WalkDir(template, ".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		data, err := fs.ReadFile(template, path)
		if err != nil {
			return err
		}
		fmt.Fprintf(digest, "%s:%d:", path, len(data))
		digest.Write(data)
		return nil
	}); err != nil {
		return "", err
	}
	dest := filepath.Join(h.dir, fmt.Sprintf("engine-%x", digest.Sum(nil)[:10]))
	if _, err := os.Stat(filepath.Join(dest, "node_modules/vite/bin/vite.js")); err == nil {
		return dest, nil
	}
	stage, err := os.MkdirTemp(h.dir, ".engine-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(stage)
	if err = os.CopyFS(stage, template); err != nil {
		return "", err
	}
	cmd, err := nodeCmd(ctx, stage)
	if err != nil {
		return "", err
	}
	npm, err := npmCLI(cmd.Path)
	if err != nil {
		return "", err
	}
	// Do not depend on a writable global npm cache or inherit registry
	// credentials/options from user or project npmrc files. Only the public
	// registry URLs and integrity hashes pinned in our template are needed.
	cache := filepath.Join(h.dir, "npm-cache")
	if err = os.MkdirAll(cache, 0700); err != nil {
		return "", err
	}
	cmd.Args = append(cmd.Args, npm, "ci", "--cache="+cache, "--userconfig="+filepath.Join(stage, ".myade-userconfig"), "--globalconfig="+filepath.Join(stage, ".myade-globalconfig"), "--ignore-scripts", "--no-audit", "--no-fund", "--include=dev", "--include=optional", "--prefer-offline", "--fetch-retries=1", "--no-update-notifier")
	if _, err = run(cmd); err != nil {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		// Do not send npm diagnostic logs (including proxy URLs) to the UI.
		if cmd.ProcessState != nil {
			return "", fmt.Errorf("准备设计引擎失败（npm ci 退出码 %d），请检查 Node.js / npm、磁盘空间及 npm 官方仓库连接", cmd.ProcessState.ExitCode())
		}
		return "", errors.New("不能启动 npm，请检查 Node.js 和 npm 是否已正确安装")
	}
	if err = os.Rename(stage, dest); err != nil {
		if _, existing := os.Stat(filepath.Join(dest, "node_modules/vite/bin/vite.js")); existing != nil {
			return "", err
		}
	}
	return dest, nil
}
func npmCLI(node string) (string, error) {
	candidates := []string{filepath.Join(filepath.Dir(node), "node_modules/npm/bin/npm-cli.js")}
	if path, err := exec.LookPath("npm"); err == nil {
		candidates = append(candidates, filepath.Join(filepath.Dir(path), "node_modules/npm/bin/npm-cli.js"))
		if cli, err := filepath.EvalSymlinks(path); err == nil && filepath.Base(cli) == "npm-cli.js" {
			candidates = append(candidates, cli)
		}
	}
	for _, p := range candidates {
		if info, err := os.Stat(p); err == nil && info.Mode().IsRegular() {
			return p, nil
		}
	}
	return "", errors.New("未找到 npm-cli.js，请安装包含 npm 的 Node.js 后重启 MYade")
}
