package agent

import (
	"context"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"time"
)

// Installation separates a detected CLI from the readiness of its bridge.
// A version check does not prove authentication or model access.
type Installation struct {
	Path, Version string
	Problem       string
}

func Inspect(ctx context.Context, id string) Installation {
	p, ok := Lookup(id)
	if !ok {
		return Installation{Problem: "未注册的 Agent"}
	}
	path, resolveErr := Resolve(id)
	cli := path
	if p.LocalCLI != nil {
		var cliErr error
		cli, cliErr = p.LocalCLI()
		if cliErr != nil {
			return Installation{Problem: cliErr.Error()}
		}
	}
	result := Installation{Path: cli}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if cli != "" {
		var err error
		result.Version, err = version(ctx, cli)
		if err != nil {
			result.Problem = "版本检查失败：" + err.Error()
			return result
		}
	}
	if path == "" {
		result.Problem = resolveErr.Error()
		return result
	}
	if path != cli {
		if _, err := version(ctx, path); err != nil {
			result.Problem = "桥接器无法启动：" + err.Error()
		}
	}
	return result
}

func version(ctx context.Context, path string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	child, err := spawn(Config{Executable: path, Cwd: filepath.Dir(path)}, "--version")
	if err != nil {
		return "", err
	}
	_ = child.in.Close()
	defer child.out.Close()
	defer child.stderr.Close()
	defer child.kill()
	go io.Copy(io.Discard, child.stderr)
	type result struct {
		text string
		err  error
	}
	done := make(chan result, 1)
	go func() {
		b, err := io.ReadAll(io.LimitReader(child.out, 4096))
		if len(b) == 4096 {
			child.kill()
		}
		wait := child.wait()
		if err == nil {
			err = wait
		}
		text, _, _ := strings.Cut(strings.TrimSpace(string(b)), "\n")
		if err == nil && (text == "" || len(text) > 160) {
			err = fmt.Errorf("未返回可识别的版本")
		}
		done <- result{strings.TrimSpace(text), err}
	}()
	select {
	case r := <-done:
		if r.err != nil {
			return "", r.err
		}
		return r.text, nil
	case <-ctx.Done():
		return "", ctx.Err()
	}
}
