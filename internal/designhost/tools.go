package designhost

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"myade/internal/myademcp"
)

type pendingTool struct {
	result chan response
	create bool
	next   string
}

type event struct {
	ID        string          `json:"id,omitempty"`
	Name      string          `json:"name"`
	Arguments json.RawMessage `json:"arguments"`
	CWD       string          `json:"cwd"`
	binding   string
}

func (h *Host) notify(name, cwd string, params any) error {
	args, err := json.Marshal(params)
	if err != nil {
		return err
	}
	select {
	case <-h.ctx.Done():
		return errInactive
	case h.events <- event{Name: name, CWD: filepath.ToSlash(cwd), Arguments: args}:
		return nil
	default:
		return errors.New("设计面板忙，请稍后重试")
	}
}

// rebind is called with mu held. Never silently redirect a pending tool to a
// new workspace, or expose a stale tool call to a reloaded page.
func (h *Host) rebind(creator string) {
	h.binding = rand.Text()
	if h.toolsChanged != nil {
		close(h.toolsChanged)
	}
	h.toolsChanged = make(chan struct{})
	for id, c := range h.calls {
		if id == creator {
			c.next = h.binding
			continue
		}
		delete(h.calls, id)
		c.result <- response{Error: errInactive.Error()}
	}
}

// WaitDesignTools can be called immediately after opening the native dock,
// before the embedded page has registered its inventory. Wake on selection
// changes as well as registration; never poll or follow a different project.
func (h *Host) WaitDesignTools(ctx context.Context, cwd string) error {
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		h.mu.Lock()
		active := cwd != "" && same(cwd, h.cwd)
		changed, ready := h.toolsChanged, len(h.tools) > 0
		h.mu.Unlock()
		if !active || h.ctx.Err() != nil {
			return errInactive
		}
		if ready {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-h.ctx.Done():
			return errInactive
		case <-changed:
		}
	}
}

func (h *Host) DesignBinding(cwd string) string {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.ctx.Err() != nil || len(h.tools) == 0 || cwd == "" || !same(cwd, h.cwd) {
		return ""
	}
	return h.binding
}
func (h *Host) DesignTools(cwd string) []myademcp.DesignTool {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.ctx.Err() != nil || cwd == "" || !same(h.cwd, cwd) {
		return nil
	}
	return slices.Clone(h.tools)
}
func (h *Host) CallDesignTool(ctx context.Context, cwd, name string, arguments json.RawMessage) (json.RawMessage, error) {
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if len(arguments) > 1<<20 {
		return nil, errors.New("设计工具参数过大")
	}
	var params struct{ Design string }
	if err := json.Unmarshal(arguments, &params); err != nil {
		return nil, err
	}
	h.mu.Lock()
	if h.ctx.Err() != nil || cwd == "" || !same(h.cwd, cwd) || myademcp.DesignBinding(ctx) != h.binding ||
		!slices.ContainsFunc(h.tools, func(t myademcp.DesignTool) bool { return t.Name == name }) {
		h.mu.Unlock()
		return nil, errInactive
	}
	if design := params.Design; design != "" {
		if !filepath.IsAbs(design) {
			design = filepath.Join(cwd, design)
		}
		if !same(design, h.active) {
			h.mu.Unlock()
			return nil, errScope
		}
	}
	return h.dispatchLocked(ctx, cwd, name, arguments, name == "vetd_create")
}

// NewDesign is for the native confirmation only, never an MCP tool. The
// renderer re-checks that the project is empty, scaffolds it with Vetta,
// and selects the new bundle using the request ID as a one-use receipt.
func (h *Host) NewDesign(ctx context.Context, cwd string) (string, error) {
	if err := h.WaitDesignTools(ctx, cwd); err != nil {
		return "", err
	}
	args, _ := json.Marshal(map[string]string{"cwd": filepath.ToSlash(cwd)})
	h.mu.Lock()
	if !same(cwd, h.cwd) || h.active != "" || h.ctx.Err() != nil {
		h.mu.Unlock()
		return "", errInactive
	}
	ctx = myademcp.WithDesignBinding(ctx, "")
	raw, err := h.dispatchLocked(ctx, cwd, "$new", args, true)
	if err != nil {
		return "", err
	}
	var result struct{ CWD, Path string }
	if json.Unmarshal(raw, &result) != nil || !same(result.CWD, cwd) || !same(filepath.Dir(result.Path), cwd) || !isBundle(result.Path) {
		return "", errScope
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if !same(h.active, result.Path) || !same(h.cwd, cwd) || myademcp.DesignBinding(ctx) != h.binding || h.ctx.Err() != nil {
		return "", errInactive
	}
	return h.active, nil
}

// Takes ownership of h.mu, publishing the call before releasing it.
func (h *Host) dispatchLocked(ctx context.Context, cwd, name string, arguments json.RawMessage, create bool) (json.RawMessage, error) {
	ev := event{ID: rand.Text(), Name: name, CWD: filepath.ToSlash(cwd), Arguments: arguments, binding: h.binding}
	call := &pendingTool{result: make(chan response, 1), create: create}
	h.calls[ev.ID] = call
	h.mu.Unlock()
	defer func() { h.mu.Lock(); delete(h.calls, ev.ID); h.mu.Unlock() }()
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-h.ctx.Done():
		return nil, errInactive
	case h.events <- ev:
	}
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-h.ctx.Done():
		return nil, errInactive
	case r := <-call.result:
		if r.Error != "" {
			return nil, errors.New(r.Error)
		}
		raw, ok := r.Result.(json.RawMessage)
		if !ok {
			return nil, errInactive
		}
		if call.next != "" {
			myademcp.SetCreatedDesignBinding(ctx, call.next)
		}
		return raw, nil
	}
}

func (h *Host) toolRPC(ctx context.Context, method string, args json.RawMessage) (any, error) {
	switch method {
	case "tools.register":
		var list []myademcp.DesignTool
		if err := json.Unmarshal(args, &list); err != nil {
			return nil, err
		}
		if len(list) > 100 {
			return nil, errScope
		}
		for _, t := range list {
			if !strings.HasPrefix(t.Name, "vetd_") || len(t.InputSchema) == 0 {
				return nil, errors.New("无效的 Vetta 工具：" + t.Name)
			}
		}
		h.mu.Lock()
		h.tools = list
		h.rebind("")
		h.mu.Unlock()
		if h.opts.Registered != nil {
			h.opts.Registered(len(list) > 0)
		}
		return nil, nil
	case "tools.next":
		timer := time.NewTimer(25 * time.Second)
		defer timer.Stop()
		for {
			select {
			case <-timer.C:
				return nil, nil
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-h.ctx.Done():
				return nil, errInactive
			case ev := <-h.events:
				if ev.ID != "" {
					h.mu.Lock()
					valid := h.calls[ev.ID] != nil && ev.binding == h.binding
					h.mu.Unlock()
					if !valid {
						continue
					}
				}
				return ev, nil
			}
		}
	case "tools.resolve":
		var r struct {
			ID     string
			Result json.RawMessage
			Error  string
		}
		if err := json.Unmarshal(args, &r); err != nil {
			return nil, err
		}
		h.mu.Lock()
		if ch := h.calls[r.ID]; ch != nil {
			delete(h.calls, r.ID)
			ch.result <- response{r.Result, r.Error}
		}
		h.mu.Unlock()
		return nil, nil
	}
	return nil, errScope
}
