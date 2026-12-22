package agenthost

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"strings"
	"time"
	"unicode"

	"myade/internal/agent"
	"myade/internal/myademcp"
)

// DesignMCP is provided by the desktop, not by an Agent. A binding is an
// opaque selection ID; it must change when the active renderer changes.
// Calls must re-check myademcp.DesignBinding(ctx) at the point of dispatch.
type DesignMCP interface {
	DesignBinding(cwd string) string
	DesignTools(cwd string) []myademcp.DesignTool
	CallDesignTool(ctx context.Context, cwd, name string, arguments json.RawMessage) (json.RawMessage, error)
}

// SetDesignMCP enables design tools independently of ask_agent. Passing nil
// revokes the renderer immediately, including pending approvals.
func (h *Host) SetDesignMCP(d DesignMCP) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed {
		return
	}
	h.design = d
	h.designGeneration++
	for _, e := range h.entries {
		if e.design != nil {
			e.design.cancel()
		}
		if !h.builtIn && !h.intelligentUI && e.bridge != nil && e.bridge.selection.binding != "" {
			e.bridge.close()
			e.bridge = nil
		}
	}
}

type designSelection struct {
	generation uint64
	binding    string
	inventory  [32]byte
}

// Query only on the prompt worker, never on a settings poll or under mu.
// Providers frequently cache MCP schemas at session initialization.
func (h *Host) designSnapshot(cwd string) (designSelection, []myademcp.DesignTool) {
	h.mu.Lock()
	d, generation := h.design, h.designGeneration
	h.mu.Unlock()
	if d != nil {
		if id := d.DesignBinding(cwd); id != "" {
			tools := myademcp.DesignTools(d.DesignTools(cwd))
			if len(tools) > 0 && d.DesignBinding(cwd) == id {
				data, _ := json.Marshal(tools)
				return designSelection{generation, id, sha256.Sum256(data)}, tools
			}
		}
	}
	return designSelection{}, nil
}

const designPrefix = approvalPrefix + "design:"

func designAction(q myademcp.DesignCall) string {
	var args map[string]json.RawMessage
	_ = json.Unmarshal(q.Arguments, &args)
	switch q.Name {
	case "vetd_history", "vetd_status", "vetd_sizes", "vetd_screenshot":
		return ""
	case "vetd_restore":
		return "恢复设计版本（将替换当前设计文件）"
	case "vetd_export":
		return "导出设计文件"
	case "vetd_create":
		return "新建设计工程"
	case "vetd_assets":
		return "访问外部素材库或下载素材"
	case "vetd_notes":
		if args["resolve"] == nil {
			return ""
		}
		return "回复并解决设计批注"
	case "vetd_direction":
		if string(args["action"]) == `"show"` {
			return ""
		}
		return "设置设计方向"
	default:
		return "修改设计"
	}
}

// A design call uses its own grant, not the once-per-turn consultation
// budget. A grant is never reused after the call, turn or binding ends.
func (h *Host) callDesign(client context.Context, e *entry, b *desktopBridge, q myademcp.DesignCall) (json.RawMessage, error) {
	h.mu.Lock()
	c, d := e.design, h.design
	if h.closed || d == nil || b == nil || e.bridge != b || b.selection.generation != h.designGeneration || c == nil || c.ctx.Err() != nil || c.done != nil || e.stopping {
		h.mu.Unlock()
		return nil, errors.New("设计工具当前不可用，请在对应工作区打开设计并重试")
	}
	cwd, binding := e.cwd, b.selection.binding
	done := make(chan struct{})
	c.done = done
	h.mu.Unlock()
	defer func() {
		h.mu.Lock()
		c.answer, c.done = nil, nil
		close(done)
		h.mu.Unlock()
	}()

	ctx, cancel := context.WithCancel(c.ctx)
	defer cancel()
	stop := context.AfterFunc(client, cancel)
	defer stop()
	valid := func() bool {
		return ctx.Err() == nil && client.Err() == nil && binding != "" && d.DesignBinding(cwd) == binding
	}
	if !valid() {
		return nil, errors.New("设计工作区已切换或请求已取消")
	}
	if action := designAction(q); action != "" {
		id := designPrefix + rand.Text()
		answer := make(chan bool, 1)
		h.mu.Lock()
		c.id, c.answer = id, answer
		h.mu.Unlock()
		// Display literal JSON using the desktop's non-Markdown approval UI.
		detail := strings.Map(func(r rune) rune {
			if unicode.Is(unicode.Cf, r) {
				return '�'
			}
			return r
		}, cwd+"\n"+q.Name+" "+string(q.Arguments))
		c.sink(agent.Event{Approval: &agent.Approval{ID: id, Title: "允许" + action + "？", Detail: detail, Options: []agent.Option{
			{ID: "deny", Label: "拒绝"}, {ID: "allow", Label: "允许本次操作", Allow: true},
		}}})
		timer := time.NewTimer(120 * time.Second)
		defer timer.Stop()
		select {
		case yes := <-answer:
			if !yes {
				return nil, errors.New("用户拒绝了本次设计操作")
			}
		case <-ctx.Done():
			c.sink(agent.Event{WithdrawnApproval: id})
			return nil, errors.New("设计操作已取消")
		case <-timer.C:
			c.sink(agent.Event{WithdrawnApproval: id})
			return nil, errors.New("设计操作审批超时")
		}
		if !valid() {
			return nil, errors.New("设计已切换，请重新确认")
		}
	}
	// Upstream batch capture allows 270 s; the desktop link also has to
	// accommodate the approval window and transport overhead.
	callCtx, cancelCall := context.WithTimeout(myademcp.WithDesignBinding(ctx, binding), 5*time.Minute)
	defer cancelCall()
	result, err := d.CallDesignTool(callCtx, cwd, q.Name, q.Arguments)
	// Every selection change, including create, revokes all older grants.
	// Only the connection that actually created this design may continue
	// in the same turn, and only with the receipt issued by the host.
	if next := myademcp.DesignBinding(callCtx); err == nil && q.Name == "vetd_create" && next != binding {
		h.mu.Lock()
		if e.bridge == b && e.design == c && c.ctx.Err() == nil {
			b.selection.binding, e.selection.binding = next, next
		}
		h.mu.Unlock()
	}
	return result, err
}
