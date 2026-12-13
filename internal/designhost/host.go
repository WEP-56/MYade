// Package designhost hosts the trusted Open Vetta plugin page, not the design
// being edited. Each design runs on a different (unprivileged) Vite origin.
package designhost

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"myade/internal/myademcp"
)

type Options struct {
	Assets     fs.FS
	DataDir    string
	Projects   []string
	CWD        string
	Capture    func(context.Context, string, json.RawMessage) (any, error)
	Attach     func(context.Context, string, string) error
	Reveal     func(context.Context, string) error
	SaveAs     func(context.Context, string) (string, error)
	Selected   func(cwd, path string)
	Registered func(ready bool)
}

type Host struct {
	opts                 Options
	dir, origin, prefix  string
	ctx                  context.Context
	cancel               context.CancelFunc
	server               *http.Server
	mu                   sync.Mutex // protects project selection and renderer dispatch
	projects             []string
	cwd, active, binding string
	tools                []myademcp.DesignTool
	toolsChanged         chan struct{}
	calls                map[string]*pendingTool
	events               chan event
	engineMu             sync.Mutex
	engines              map[string]*engine
	installMu, historyMu sync.Mutex
}

var errScope = errors.New("请选择已添加到 MYade 工作区的 .vetd 设计")
var errInactive = errors.New("设计面板已关闭或目标已切换，请重新选择设计")

func Start(o Options) (*Host, error) {
	if o.Assets == nil || !filepath.IsAbs(o.DataDir) {
		return nil, errors.New("设计面板资源或数据目录缺失")
	}
	if _, err := fs.Stat(o.Assets, "index.html"); err != nil {
		return nil, err
	}
	dir := filepath.Join(o.DataDir, "design")
	if err := os.MkdirAll(filepath.Join(dir, "state"), 0700); err != nil {
		return nil, err
	}
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(context.Background())
	h := &Host{opts: o, ctx: ctx, cancel: cancel, dir: dir, origin: "http://" + ln.Addr().String(), prefix: "/" + rand.Text() + "/",
		toolsChanged: make(chan struct{}), events: make(chan event, 128), calls: make(map[string]*pendingTool), engines: make(map[string]*engine)}
	h.mu.Lock()
	h.setProjects(o.Projects, o.CWD)
	h.mu.Unlock()
	h.server = &http.Server{Handler: h, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 60 * time.Second, IdleTimeout: 45 * time.Second,
		BaseContext: func(net.Listener) context.Context { return ctx }}
	go h.server.Serve(ln)
	return h, nil
}
func (h *Host) URL() string { return h.origin + h.prefix }
func (h *Host) Close() error {
	h.cancel()
	return h.server.Close()
}
func (h *Host) Active() string { h.mu.Lock(); defer h.mu.Unlock(); return h.active }

func (h *Host) setProjects(projects []string, cwd string) {
	h.projects = []string{}
	for _, p := range projects {
		if filepath.IsAbs(p) && !strings.HasPrefix(filepath.ToSlash(p), "//") && !slices.Contains(h.projects, filepath.Clean(p)) {
			h.projects = append(h.projects, filepath.Clean(p))
		}
	}
	selected := ""
	for _, p := range h.projects {
		if same(p, cwd) {
			selected = p
			break
		}
	}
	if selected == "" && len(h.projects) > 0 {
		selected = h.projects[0]
	}
	if !same(h.cwd, selected) {
		h.cwd = selected
		h.active = ""
		h.rebind("")
	}
}

func (h *Host) SetProjects(projects []string, cwd string) {
	h.mu.Lock()
	old, oldCwd := h.projects, h.cwd
	h.setProjects(projects, cwd)
	changed := !slices.Equal(old, h.projects) || oldCwd != h.cwd
	payload := h.projectState()
	h.mu.Unlock()
	if changed {
		h.notify("$projects", payload.CWD, payload)
		h.pruneEngines()
	}
}

type projectState struct {
	Projects []string `json:"projects"`
	CWD      string   `json:"cwd"`
}

func (h *Host) projectState() projectState {
	out := projectState{Projects: make([]string, len(h.projects)), CWD: filepath.ToSlash(h.cwd)}
	for i, p := range h.projects {
		out.Projects[i] = filepath.ToSlash(p)
	}
	return out
}
func (h *Host) Open(path string) error {
	target, err := h.scope(path, false)
	if err != nil || !isDesignOrPackage(target.absolute()) {
		return errScope
	}
	if _, err = target.stat(); err != nil {
		return err
	}
	return h.notify("$open", target.root, map[string]string{"path": filepath.ToSlash(target.absolute())})
}

// Surface changes presentation only: do not rebind tools, reload a design
// or stop its Vite process when moving the same page to the other pane.
func (h *Host) Surface(surface string) error {
	if surface != "dock" && surface != "gallery" {
		return errors.New("无效的设计视图")
	}
	return h.notify("$surface", "", map[string]string{"surface": surface})
}

func (h *Host) Turn(cwd string, running bool) {
	h.mu.Lock()
	ok := same(cwd, h.cwd) && h.cwd != ""
	h.mu.Unlock()
	if ok {
		h.notify("$turn", cwd, map[string]bool{"running": running})
	}
}

type request struct {
	Method string          `json:"method"`
	Args   json.RawMessage `json:"args"`
}
type response struct {
	Result any    `json:"result"`
	Error  string `json:"error,omitempty"`
}

// No ambient cookie, cross-origin RPC, or URL-based command API. A random path
// also separates independent windows. Never leak it to an embedded design.
func (h *Host) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self' 'wasm-unsafe-eval'; style-src 'self' 'unsafe-inline' https:; img-src 'self' data: blob: https: http://127.0.0.1:*; font-src 'self' data: https:; worker-src 'self' blob:; connect-src 'self' https: blob: data: http://127.0.0.1:*; frame-src http://127.0.0.1:* blob:; frame-ancestors 'none'; object-src 'none'; base-uri 'none'; form-action 'none'")
	if "http://"+r.Host != h.origin || !strings.HasPrefix(r.URL.Path, h.prefix) {
		http.NotFound(w, r)
		return
	}
	if r.URL.Path != h.prefix+"rpc" {
		if r.Method != "GET" && r.Method != "HEAD" {
			http.NotFound(w, r)
			return
		}
		http.StripPrefix(strings.TrimSuffix(h.prefix, "/"), http.FileServerFS(h.opts.Assets)).ServeHTTP(w, r)
		return
	}
	if r.Method != "POST" || r.Header.Get("Origin") != h.origin || !strings.EqualFold(strings.TrimSpace(strings.Split(r.Header.Get("Content-Type"), ";")[0]), "application/json") {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	var req request
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 96<<20)).Decode(&req); err != nil {
		http.Error(w, "invalid design request", http.StatusBadRequest)
		return
	}
	result, err := h.invoke(r.Context(), req.Method, req.Args)
	resp := response{Result: result}
	if err != nil {
		resp.Error = err.Error()
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(resp)
}

func (h *Host) invoke(ctx context.Context, method string, args json.RawMessage) (any, error) {
	if strings.HasPrefix(method, "fs.") || strings.HasPrefix(method, "storage.") {
		return h.fileRPC(ctx, method, args)
	}
	if strings.HasPrefix(method, "tools.") {
		return h.toolRPC(ctx, method, args)
	}
	if method == "projects" {
		h.mu.Lock()
		defer h.mu.Unlock()
		return h.projectState(), nil
	}
	var a struct {
		Path, CWD, Text, URL, OutDir, ToolID string
		Request                              json.RawMessage
	}
	if err := json.Unmarshal(args, &a); err != nil {
		return nil, err
	}
	if method == "capture" {
		if h.opts.Capture == nil || len(args) > 1<<20 {
			return nil, errors.New("离屏截图不可用或参数过大")
		}
		u, err := url.Parse(a.URL)
		if err != nil || u.Scheme != "http" || u.User != nil || u.Path != "/" || u.Fragment != "" {
			return nil, errScope
		}
		engineURL := "http://" + u.Host + "/"
		if !h.ownsEngine(engineURL) {
			return nil, errScope
		}
		return h.opts.Capture(ctx, engineURL, args)
	}
	if method == "active" && a.Path == "" {
		return nil, h.selectDesign(a.CWD, "", "")
	}
	p, err := h.scope(a.Path, false)
	if err != nil {
		return nil, err
	}
	switch method {
	case "reveal":
		if h.opts.Reveal != nil {
			return nil, h.opts.Reveal(ctx, p.absolute())
		}
	case "attach":
		if h.opts.Attach != nil {
			return nil, h.opts.Attach(ctx, p.absolute(), a.Text)
		}
	case "active":
		if info, err := p.stat(); err != nil || !isBundle(p.absolute()) || !info.IsDir() {
			return nil, errScope
		}
		return nil, h.selectDesign(p.root, p.absolute(), a.ToolID)
	case "engine.start", "engine.stop", "engine.build", "history.run":
		if !isBundle(p.absolute()) {
			return nil, errScope
		}
		if method == "engine.stop" {
			h.stopEngine(p.absolute())
			return nil, nil
		}
		if info, err := p.stat(); err != nil || !info.IsDir() {
			return nil, errScope
		}
		if method == "history.run" {
			return h.history(ctx, p.absolute(), a.Request)
		}
		if method == "engine.start" {
			return h.startEngine(ctx, p.absolute())
		}
		return nil, h.build(ctx, p.absolute(), a.OutDir)
	}
	return nil, fmt.Errorf("此设计操作尚未启用：%s", method)
}

func (h *Host) selectDesign(cwd, path, toolID string) error {
	h.mu.Lock()
	if cwd == "" {
		cwd = h.cwd
	}
	if cwd != "" && !slices.ContainsFunc(h.projects, func(s string) bool { return same(s, cwd) }) {
		h.mu.Unlock()
		return errScope
	}
	changed := !same(cwd, h.cwd) || !same(path, h.active)
	if toolID != "" {
		call := h.calls[toolID]
		if !same(h.cwd, cwd) || call == nil || !call.create || call.next != "" {
			h.mu.Unlock()
			return errInactive
		}
	}
	if changed {
		h.rebind(toolID)
		h.cwd = filepath.Clean(cwd)
		if cwd == "" {
			h.cwd = ""
		}
		h.active = path
	}
	h.mu.Unlock()
	if changed && h.opts.Selected != nil {
		h.opts.Selected(cwd, path)
	}
	return nil
}
