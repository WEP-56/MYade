package agenthost

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"time"

	"myade/internal/agent"
	"myade/internal/myademcp"
)

const approvalPrefix = "myade:consult:"

type desktopBridge struct {
	*myademcp.Link
	selection designSelection
}

func (b *desktopBridge) close() {
	if b != nil {
		b.Close()
	}
}

func (h *Host) newBridge(e *entry, parent string, enabled, uiEnabled bool, selection designSelection, tools []myademcp.DesignTool) (*desktopBridge, error) {
	b := &desktopBridge{selection: selection}
	var ask myademcp.Handler
	if enabled {
		ask = func(ctx context.Context, q myademcp.Request) (string, error) {
			return h.ask(ctx, e, b, q)
		}
	}
	var render myademcp.UIHandler
	if uiEnabled {
		render = func(ctx context.Context, raw json.RawMessage) (string, error) { return h.renderUI(ctx, e, b, raw) }
	}
	link, err := myademcp.NewWithUI(parent, ask, tools, func(ctx context.Context, q myademcp.DesignCall) (json.RawMessage, error) {
		return h.callDesign(ctx, e, b, q)
	}, render)
	if err != nil {
		return nil, err
	}
	b.Link = link
	return b, nil
}

// A bridge belongs to the connection, but approval and the one-call
// budget are tied to one specific foreground turn. Host.mu protects them.
type consultation struct {
	ctx     context.Context
	cancel  context.CancelFunc
	sink    agent.Sink
	id      string
	target  string
	started bool
	answer  chan bool
	done    chan struct{}
}

func (h *Host) beginConsult(ctx context.Context, e *entry, b *desktopBridge, sink agent.Sink) func() {
	h.mu.Lock()
	defer h.mu.Unlock()
	if sink == nil || h.closed || e.bridge != b || ctx.Err() != nil {
		return func() {}
	}
	newTurn := func() *consultation {
		child, cancel := context.WithCancel(ctx)
		return &consultation{ctx: child, cancel: cancel, sink: sink}
	}
	if h.builtIn {
		e.consult = newTurn()
	}
	if h.intelligentUI {
		e.uiTurn = &uiTurn{ctx: ctx, sink: sink, revisions: map[string]int{}}
	}
	if h.design != nil && b.selection.binding != "" && b.selection.generation == h.designGeneration {
		e.design = newTurn()
	}
	return func() {
		h.mu.Lock()
		var waiting []chan struct{}
		for _, c := range []*consultation{e.consult, e.design} {
			if c != nil {
				c.cancel()
				if c.done != nil {
					waiting = append(waiting, c.done)
				}
			}
		}
		e.consult, e.design, e.uiTurn = nil, nil, nil
		h.mu.Unlock()
		for _, done := range waiting {
			<-done
		}
	}
}

// Host.mu held. Never forward late desktop answers to a native provider.
func (h *Host) decide(e *entry, id, option string) error {
	if e != nil && !e.stopping && !h.closed {
		c := e.consult
		if strings.HasPrefix(id, designPrefix) {
			c = e.design
		}
		if c != nil && c.id == id && c.answer != nil && c.ctx.Err() == nil && (option == "allow" || option == "deny") {
			c.answer <- option == "allow"
			c.answer = nil
			return nil
		}
	}
	return errors.New("本次协作请求已结束")
}

func (h *Host) ask(client context.Context, e *entry, b *desktopBridge, q myademcp.Request) (string, error) {
	h.mu.Lock()
	c := e.consult
	if !h.builtIn || h.closed || e.bridge != b || c == nil || c.ctx.Err() != nil || c.done != nil || e.stopping || q.Agent == e.providerID {
		h.mu.Unlock()
		return "", errors.New("当前不可委派，每轮最多咨询一次")
	}
	if h.disabled[e.providerID] || h.disabled[q.Agent] {
		h.mu.Unlock()
		return "", errAgentDisabled
	}
	target, ok := agent.Lookup(q.Agent)
	if !ok || (target.ID != agent.Codex && target.ID != agent.Claude) {
		h.mu.Unlock()
		return "", errors.New("该 Agent 暂不支持只读协作")
	}
	cwd := e.cwd
	id := approvalPrefix + rand.Text()
	answer := make(chan bool, 1)
	c.target = target.ID
	c.id, c.answer, c.done = id, answer, make(chan struct{})
	h.mu.Unlock()
	defer close(c.done)
	ctx, cancel := context.WithTimeout(c.ctx, 150*time.Second)
	defer cancel()
	stop := context.AfterFunc(client, cancel)
	defer stop()
	defer func() {
		h.mu.Lock()
		c.answer = nil
		h.mu.Unlock()
	}()
	c.sink(agent.Event{Approval: &agent.Approval{ID: id, Title: "允许将以下任务发给 " + target.Name + "？（单轮只读，消耗目标模型额度）", Detail: q.Task, Options: []agent.Option{
		{ID: "deny", Label: "拒绝协作"}, {ID: "allow", Label: "允许本次协作", Allow: true},
	}}})
	select {
	case <-ctx.Done():
		c.sink(agent.Event{WithdrawnApproval: id})
		return "", errors.New("协作请求已取消或超时")
	case yes := <-answer:
		if !yes {
			return "", errors.New("用户拒绝了本次协作")
		}
	}
	// A switch may change while the approval dialog is open. Serialize the
	// final grant with SetDisabledAgents, not with the potentially slow worker.
	h.mu.Lock()
	blocked := h.disabled[e.providerID] || h.disabled[target.ID] || c.ctx.Err() != nil
	c.started = !blocked
	h.mu.Unlock()
	if blocked || ctx.Err() != nil || client.Err() != nil {
		return "", errors.New("协作已取消")
	}
	workerCtx, stopWorker := context.WithTimeout(ctx, 90*time.Second)
	defer stopWorker()
	open := h.openWorker
	if open == nil {
		open = agent.OpenConsultant
	}
	s, err := open(workerCtx, target.ID, cwd)
	if err != nil {
		return "", errors.New("无法建立只读协作，请检查目标 Agent 是否已安装、登录且支持受限模式")
	}
	defer s.Close()
	// Agent output only. No UI prefills, raw protocol errors, history, or
	// request/approval data from the worker may leak into the parent.
	var mu sync.Mutex
	var reply strings.Builder
	err = s.Prompt(workerCtx, q.Task, func(ev agent.Event) {
		mu.Lock()
		defer mu.Unlock()
		if ev.Approval != nil || len(ev.Text) > myademcp.MaxReply-reply.Len() {
			stopWorker()
			return
		}
		reply.WriteString(ev.Text)
	})
	mu.Lock()
	defer mu.Unlock()
	if err != nil || workerCtx.Err() != nil || strings.TrimSpace(reply.String()) == "" {
		return "", errors.New("只读协作未完成：请求已取消、超时、需要额外权限或结果不可用")
	}
	return reply.String(), nil
}
