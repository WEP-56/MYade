package agent

import (
	"context"
	"errors"
	"path/filepath"
	"runtime"
	"strings"
)

func (s *codexSession) NativeID() string {
	if s.consult {
		return ""
	}
	return s.thread
}

type codexThreadInfo struct {
	ID, Cwd, HistoryMode string
	Ephemeral            bool
	Status               struct{ Type string }
}

var (
	errCodexBusy     = errors.New("原 Codex 会话正被占用，请先关闭其他客户端中的该会话，再重试")
	errCodexMissing  = errors.New("找不到原 Codex 会话，请检查当前 Codex 配置和会话是否仍存在")
	errCodexMismatch = errors.New("Codex 返回的会话或工作目录与原会话不符")
)

func codexThreadError(err error) error {
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	var rpc *rpcError
	if errors.As(err, &rpc) {
		msg := strings.ToLower(rpc.Message)
		switch {
		case strings.Contains(msg, "already has an active writer"), strings.Contains(msg, "thread is busy"), strings.Contains(msg, "thread is locked"):
			return errCodexBusy
		case strings.Contains(msg, "no rollout found"), strings.Contains(msg, "thread not loaded"), strings.Contains(msg, "thread not found"), strings.Contains(msg, "invalid thread id"):
			return errCodexMissing
		}
	}
	// A failed RPC may echo a provider configuration or conversation content.
	return errors.New("无法访问原 Codex 会话，请检查 Codex CLI 与工作区后重试")
}

func (t codexThreadInfo) verify(c Config, interactive bool) error {
	if t.Ephemeral || t.ID == "" || t.ID != c.NativeID || !filepath.IsAbs(t.Cwd) || !filepath.IsAbs(c.Cwd) {
		return errCodexMismatch
	}
	same := func(p string) bool {
		a, b := filepath.Clean(p), filepath.Clean(t.Cwd)
		return a == b || runtime.GOOS == "windows" && strings.EqualFold(a, b)
	}
	if !same(c.Cwd) {
		// Only resolve the directory the user already selected, never a path
		// supplied by the app-server.
		canonical, err := filepath.EvalSymlinks(c.Cwd)
		if err != nil || !same(canonical) {
			return errCodexMismatch
		}
	}
	if interactive && t.Status.Type == "active" {
		return errCodexBusy
	}
	return nil
}

func (s *codexSession) threadMetadata(ctx context.Context, c Config, interactive bool) (codexThreadInfo, error) {
	var meta struct{ Thread codexThreadInfo }
	if err := s.rpc.call(ctx, "thread/read", map[string]any{"threadId": c.NativeID, "includeTurns": false}, &meta); err != nil {
		return codexThreadInfo{}, codexThreadError(err)
	}
	return meta.Thread, meta.Thread.verify(c, interactive)
}
