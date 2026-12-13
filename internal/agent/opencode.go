package agent

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/url"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"time"
)

const OpenCode = "opencode"

type openCodeDriver struct{}

func init() {
	register(Provider{ID: OpenCode, Name: "OpenCode", Protocol: "OpenCode v2", Command: "opencode", PathEnv: "MYADE_OPENCODE_PATH", Driver: openCodeDriver{},
		DocsURL: "https://opencode.ai/docs/", Setup: "OpenCode 2.x 可直接选用内置免费模型。用 opencode models 查看模型，opencode auth login 连接其他提供商，opencode upgrade 更新。",
		Permissions: []Permission{PermissionAsk, PermissionPlan}})
}

type ocServer struct {
	child                    *process
	client                   *http.Client
	base, password, location string
	done                     chan struct{}
	once                     sync.Once
}

func (s *ocServer) Close() {
	s.once.Do(func() {
		close(s.done)
		s.client.CloseIdleConnections()
		s.child.kill()
		s.child.in.Close()
		s.child.out.Close()
		s.child.stderr.Close()
	})
}
func (s *ocServer) Alive() bool {
	select {
	case <-s.done:
		return false
	default:
		return true
	}
}

var ocAddress = regexp.MustCompile(`server listening on (http://127\.0\.0\.1:[0-9]+)\s*$`)

// Use a private v2 server per conversation. Model probes don't create sessions.
func startOpenCode(ctx context.Context, c Config) (*ocServer, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	password := rand.Text()
	c.env = maps.Clone(c.env)
	if c.env == nil {
		c.env = map[string]string{}
	}
	c.env["OPENCODE_PASSWORD"] = password
	child, err := spawn(c, "serve", "--hostname", "127.0.0.1", "--port", "0")
	if err != nil {
		return nil, err
	}
	s := &ocServer{child: child, done: make(chan struct{}), password: password, location: "?location[directory]=" + url.QueryEscape(c.Cwd),
		client: &http.Client{Transport: &http.Transport{ResponseHeaderTimeout: handshakeTimeout}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
	ready := make(chan string, 1)
	go func() { _, _ = io.Copy(io.Discard, child.stderr) }()
	go func() { _ = child.wait(); s.Close() }()
	go func() {
		scan := bufio.NewScanner(child.out)
		for scan.Scan() {
			if m := ocAddress.FindStringSubmatch(scan.Text()); m != nil {
				ready <- m[1] + "/api"
				_, _ = io.Copy(io.Discard, child.out)
				return
			}
		}
		s.Close()
	}()
	select {
	case <-ctx.Done():
		s.Close()
		return nil, ctx.Err()
	case <-s.done:
		return nil, errors.New("OpenCode 服务启动失败，请检查本机版本和配置")
	case s.base = <-ready:
		return s, nil
	}
}

func (s *ocServer) request(ctx context.Context, method, path string, body any) (*http.Response, error) {
	var data io.Reader
	if body != nil {
		data = bytes.NewReader(raw(body))
	}
	req, err := http.NewRequestWithContext(ctx, method, s.base+path, data)
	if err != nil {
		return nil, err
	}
	req.SetBasicAuth("opencode", s.password)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if path == "/event" {
		req.Header.Set("Accept", "text/event-stream")
	}
	r, err := s.client.Do(req)
	if err != nil {
		return nil, err
	}
	if r.StatusCode/100 != 2 {
		defer r.Body.Close()
		var api struct {
			Type, Message string
			Data          struct{ Message string }
		}
		_ = json.NewDecoder(io.LimitReader(r.Body, 64<<10)).Decode(&api)
		msg := api.Message
		if msg == "" {
			msg = api.Data.Message
		}
		if msg == "" {
			msg = api.Type
		}
		return nil, fmt.Errorf("OpenCode HTTP %s %s", r.Status, diagnostic(msg))
	}
	return r, nil
}

func (s *ocServer) call(ctx context.Context, method, path string, body, out any) error {
	ctx, cancel := context.WithTimeout(ctx, handshakeTimeout)
	defer cancel()
	r, err := s.request(ctx, method, path, body)
	if err != nil {
		return err
	}
	defer r.Body.Close()
	if out == nil {
		_, err = io.Copy(io.Discard, r.Body)
		return err
	}
	if err := json.NewDecoder(r.Body).Decode(out); err != nil {
		return fmt.Errorf("OpenCode v2 响应无效：%w", err)
	}
	return nil
}

type ocModel struct {
	ID, ProviderID, Name string
	Enabled              bool
	Limit                struct{ Context int64 }
	Variants             []struct{ ID string }
}

func (m ocModel) key() string {
	if m.ID == "" {
		return ""
	}
	return m.ProviderID + "/" + m.ID
}
func (s *ocServer) models(ctx context.Context) (Catalog, map[string]int64, error) {
	// Like Paseo, wait for location plugins before reading the cold inventory.
	for {
		var plugins struct{ Data []json.RawMessage }
		if err := s.call(ctx, "GET", "/plugin"+s.location, nil, &plugins); err != nil {
			return Catalog{}, nil, err
		}
		if len(plugins.Data) > 0 {
			break
		}
		select {
		case <-ctx.Done():
			return Catalog{}, nil, fmt.Errorf("OpenCode 插件初始化：%w", ctx.Err())
		case <-time.After(50 * time.Millisecond):
		}
	}
	var list struct{ Data []ocModel }
	var def struct{ Data ocModel }
	if err := s.call(ctx, "GET", "/model"+s.location+"&types=chat", nil, &list); err != nil {
		return Catalog{}, nil, err
	}
	if err := s.call(ctx, "GET", "/model/default"+s.location, nil, &def); err != nil {
		return Catalog{}, nil, err
	}
	cat := Catalog{Current: Settings{Model: def.Data.key()}}
	windows := map[string]int64{}
	for _, v := range list.Data {
		if !v.Enabled {
			continue
		}
		m := Model{ID: v.key(), Label: v.Name + " · " + v.ProviderID}
		for _, effort := range v.Variants {
			if effort.ID != "default" {
				m.Efforts = append(m.Efforts, Effort{ID: effort.ID, Label: effort.ID})
			}
		}
		cat.Models = append(cat.Models, m)
		windows[m.ID] = v.Limit.Context
	}
	return cat, windows, nil
}

func (openCodeDriver) ReadCatalog(ctx context.Context, c Config) (Catalog, error) {
	ctx, cancel := context.WithTimeout(ctx, handshakeTimeout)
	defer cancel()
	server, err := startOpenCode(ctx, c)
	if err != nil {
		return Catalog{}, err
	}
	defer server.Close()
	cat, _, err := server.models(ctx)
	if err == nil {
		cat.Commands = server.commands(ctx)
	}
	return cat, err
}

type ocSession struct {
	steerInbox
	*ocServer
	serial              sync.Mutex
	catalog             Catalog
	defaultModel        string
	windows             map[string]int64
	cwd, id, path, mode string
	mu                  sync.Mutex
	pending             map[string]*ocRequest
	seq                 int
}

func (openCodeDriver) Open(ctx context.Context, c Config) (Session, error) {
	ctx, cancel := context.WithTimeout(ctx, handshakeTimeout)
	defer cancel()
	server, err := startOpenCode(ctx, c)
	if err != nil {
		return nil, err
	}
	cat, windows, err := server.models(ctx)
	if err != nil {
		server.Close()
		return nil, err
	}
	for _, m := range c.MCP {
		if m.Type == "sse" {
			server.Close()
			return nil, unsupportedMCP(m.Name, "OpenCode", "SSE")
		}
		config := openCodeMCPEntry(m, c.Cwd)
		if err := server.call(ctx, "PUT", "/experimental/mcp/"+url.PathEscape(m.Name)+server.location, map[string]any{"config": config}, nil); err != nil {
			server.Close()
			return nil, fmt.Errorf("OpenCode 未能注册 MCP %s", m.Name)
		}
	}
	cat.Commands = server.commands(ctx)
	s := &ocSession{ocServer: server, cwd: c.Cwd, catalog: cat, defaultModel: cat.Current.Model, windows: windows, pending: map[string]*ocRequest{}}
	if c.NativeID != "" {
		if err := s.resume(ctx, c.NativeID); err != nil {
			server.Close()
			return nil, err
		}
	}
	return s, nil
}

func (s *ocSession) NativeID() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.id
}

// OpenCode v2 has no separate resume operation. Verify the exact stored
// session in this server before any command, mode or model mutation.
var ocID = regexp.MustCompile("^[a-zA-Z0-9_-]{1,160}$")

type ocSessionInfo struct {
	ID, Agent, ParentID string
	Time                struct{ Archived, Busy, Idle, Updated int64 }
	Location            struct{ Directory string }
	Model               struct{ ID, ProviderID, Variant string }
	Revert              *struct{ MessageID string }
}

func (s *ocServer) sessionInfo(ctx context.Context, id, cwd string) (ocSessionInfo, error) {
	if !ocID.MatchString(id) || id == "active" {
		return ocSessionInfo{}, errors.New("OpenCode 原会话 ID 无效")
	}
	var info struct{ Data ocSessionInfo }
	r, err := s.request(ctx, "GET", "/session/"+url.PathEscape(id), nil)
	if err != nil {
		return ocSessionInfo{}, errors.New("无法读取 OpenCode 原会话，请检查本机记录和版本")
	}
	defer r.Body.Close()
	if json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&info) != nil {
		return ocSessionInfo{}, errors.New("OpenCode 会话信息无效")
	}
	d := info.Data
	a, b := filepath.Clean(d.Location.Directory), filepath.Clean(cwd)
	sameDir := a == b || runtime.GOOS == "windows" && strings.EqualFold(a, b)
	if d.ID != id || d.ParentID != "" || d.Time.Archived != 0 || !filepath.IsAbs(a) || !sameDir {
		return ocSessionInfo{}, errors.New("OpenCode 原会话不可用或不属于当前工作区")
	}
	return d, nil
}

func (s *ocSession) resume(ctx context.Context, id string) error {
	d, err := s.sessionInfo(ctx, id, s.cwd)
	if err != nil {
		return err
	}
	path := "/session/" + url.PathEscape(id)
	var active struct{ Data map[string]any }
	if err := s.call(ctx, "GET", "/session/active", nil, &active); err != nil || active.Data == nil {
		return errors.New("无法确认 OpenCode 原会话状态")
	}
	if _, ok := active.Data[id]; ok || d.Time.Busy > d.Time.Idle {
		return errors.New("OpenCode 原会话仍在运行，请稍后重试")
	}
	s.id, s.path, s.mode = id, path, d.Agent
	s.catalog.Current.Model = ""
	if d.Model.ID != "" {
		s.catalog.Current.Model = d.Model.ProviderID + "/" + d.Model.ID
	}
	s.catalog.Current.Effort = d.Model.Variant
	return nil
}

func (s *ocSession) configure(ctx context.Context, cfg Settings) error {
	mode := "build"
	if cfg.Permission == PermissionPlan {
		mode = "plan"
	}
	model := cfg.Model
	if model == "" {
		model = s.defaultModel
	}
	ref := map[string]string{}
	if model != "" {
		m, ok := s.catalog.model(model)
		if !ok {
			return errModel
		}
		provider, id, _ := strings.Cut(model, "/")
		ref["id"], ref["providerID"] = id, provider
		if cfg.Effort != "" {
			if !m.supports(cfg.Effort) {
				return errEffort
			}
			ref["variant"] = cfg.Effort
		}
	} else if cfg.Effort != "" {
		return errEffort
	}
	if s.id == "" {
		args := map[string]any{"location": map[string]string{"directory": s.cwd}, "agent": mode}
		if model != "" {
			args["model"] = ref
		}
		var session struct{ Data struct{ ID string } }
		if err := s.call(ctx, "POST", "/session", args, &session); err != nil {
			return err
		}
		if session.Data.ID == "" {
			return errors.New("OpenCode 未返回会话 ID")
		}
		s.mu.Lock()
		s.id = session.Data.ID
		s.mu.Unlock()
		s.path = "/session/" + url.PathEscape(s.id)
	} else {
		if mode != s.mode {
			if err := s.call(ctx, "POST", s.path+"/agent", map[string]string{"agent": mode}, nil); err != nil {
				return err
			}
			s.mode = mode
		}
		if model != "" && (s.catalog.Current.Model != model || s.catalog.Current.Effort != cfg.Effort) {
			if err := s.call(ctx, "POST", s.path+"/model", map[string]any{"model": ref}, nil); err != nil {
				return err
			}
		}
	}
	s.mode = mode
	s.catalog.Current = Settings{Model: model, Effort: cfg.Effort, Permission: cfg.Permission}
	return nil
}
