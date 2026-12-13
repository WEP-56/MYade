package agent

import (
	"context"
	"encoding/json"
	"errors"
	"time"
)

// VerifyDesignTools queries the live thread, not Codex's global list (which
// does not include thread/start config overrides). Never copy arbitrary
// provider diagnostics, tool descriptions or environment data into chat.
func (s *codexSession) VerifyDesignTools(parent context.Context, names []string) error {
	ctx, cancel := context.WithTimeout(parent, 6*time.Second)
	defer cancel()
	s.turnMu.Lock()
	thread := s.thread
	s.turnMu.Unlock()
	if thread == "" || len(names) == 0 {
		return errDesignInventory
	}
	for attempt := 0; ; attempt++ {
		starting, err := checkDesignInventory(ctx, thread, names, s.rpc.call)
		if parent.Err() != nil {
			return parent.Err()
		}
		if !starting || attempt >= 2 {
			return err
		}
		select {
		case <-ctx.Done():
			if parent.Err() != nil {
				return parent.Err()
			}
			return errDesignInventory
		case <-time.After(time.Duration(attempt+1) * 150 * time.Millisecond):
		}
	}
}

var errDesignInventory = errors.New("Codex 未确认当前会话的 MYade 设计工具，消息尚未发送。请重新打开设计面板并确认此工作区的 MCP 开关，或检查 Codex CLI 版本后重试")

type designRPC func(ctx context.Context, method string, args, out any) error

func checkDesignInventory(ctx context.Context, thread string, names []string, call designRPC) (starting bool, err error) {
	args := map[string]string{"threadId": thread, "serverName": "myade", "detail": "toolsAndAuthOnly"}
	seen := make(map[string]bool)
	for {
		var page struct {
			Data []struct {
				Name, RuntimeStatus, HTTPOrigin, PluginID string
				ToolsError                                json.RawMessage
				Tools                                     map[string]struct{ Name string }
			}
			NextCursor string
		}
		if err := call(ctx, "mcpServerStatus/list", args, &page); err != nil {
			// Older CLI builds only accept threadId and cursor. Keep the
			// thread constraint; a global server cannot prove activation.
			var rpc *rpcError
			if errors.As(err, &rpc) && rpc.Code == -32602 && args["serverName"] != "" {
				delete(args, "serverName")
				delete(args, "detail")
				continue
			}
			return false, errDesignInventory
		}
		for _, server := range page.Data {
			if server.Name != "myade" {
				continue
			}
			switch server.RuntimeStatus {
			case "starting", "notStarted":
				return true, errDesignInventory
			case "connected", "": // Older versions do not report runtimeStatus.
			default:
				return false, errDesignInventory
			}
			if server.HTTPOrigin != "" || server.PluginID != "" || len(server.ToolsError) != 0 && string(server.ToolsError) != "null" {
				return false, errDesignInventory
			}
			for _, name := range names {
				if tool, ok := server.Tools[name]; !ok || tool.Name != name {
					return false, errDesignInventory
				}
			}
			return false, nil
		}
		if page.NextCursor == "" || seen[page.NextCursor] || len(seen) >= 16 {
			return false, errDesignInventory
		}
		seen[page.NextCursor] = true
		args["cursor"] = page.NextCursor
	}
}
