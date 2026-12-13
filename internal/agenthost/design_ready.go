package agenthost

import (
	"context"
	"errors"
	"fmt"
	"time"

	"myade/internal/agent"
	"myade/internal/myademcp"
)

var errDesignChanged = errors.New("设计面板、工作区或 MCP 授权已改变，消息尚未发送。请确认后重试")

// A newly mounted renderer needs to register its real inventory before
// a provider caches it. Wait on that event only for the opted-in project,
// never poll, and never silently submit a turn with an empty inventory.
func (h *Host) turnDesign(ctx context.Context, cwd string) (designSelection, []myademcp.DesignTool, error) {
	h.mu.Lock()
	d, generation := h.design, h.designGeneration
	h.mu.Unlock()
	selected := false
	if w, ok := d.(interface {
		WaitDesignTools(context.Context, string) (bool, error)
	}); ok {
		wait, cancel := context.WithTimeout(ctx, 5*time.Second)
		var err error
		selected, err = w.WaitDesignTools(wait, cwd)
		cancel()
		if ctx.Err() != nil {
			return designSelection{}, nil, ctx.Err()
		}
		if err != nil {
			return designSelection{}, nil, errors.New("设计工具尚未就绪，消息尚未发送。请在当前工作区打开设计面板后重试")
		}
	}
	selection, tools := h.designSnapshot(cwd)
	if selected && (selection.binding == "" || selection.generation != generation) {
		return designSelection{}, nil, errDesignChanged
	}
	return selection, tools, nil
}

func (h *Host) designCurrent(cwd string, selection designSelection) bool {
	h.mu.Lock()
	d, generation := h.design, h.designGeneration
	h.mu.Unlock()
	if selection.binding == "" {
		return d == nil || d.DesignBinding(cwd) == ""
	}
	return d != nil && selection.generation == generation && d.DesignBinding(cwd) == selection.binding
}

func (h *Host) verifyDesign(ctx context.Context, provider, cwd string, s agent.Session, b *desktopBridge, selection designSelection, tools []myademcp.DesignTool) error {
	if !h.designCurrent(cwd, selection) {
		return errDesignChanged
	}
	if len(tools) == 0 || provider != agent.Codex {
		return nil
	}
	verifier, ok := s.(interface {
		VerifyDesignTools(context.Context, []string) error
	})
	if !ok || b == nil {
		return errDesignChanged
	}
	names := make([]string, len(tools))
	for i, t := range tools {
		names[i] = t.Name
	}
	if err := verifier.VerifyDesignTools(ctx, names); err != nil {
		return err
	}
	// A same-named unrelated MCP must not be mistaken for this bridge.
	if !b.InventoryRead() {
		return errors.New("Codex 未连接本会话的 MYade MCP，消息尚未发送。请检查同名 MCP 或重新打开设计面板")
	}
	if !h.designCurrent(cwd, selection) {
		return errDesignChanged
	}
	return nil
}

func designNotice(count int) agent.Event {
	return agent.Event{Notice: fmt.Sprintf("Codex 已确认本会话的 MYade 设计工具：%d 项", count)}
}
