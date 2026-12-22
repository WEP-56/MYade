// Package myademcp provides a private desktop link for one native session.
// Neither a project path nor a user approval crosses that link.
package myademcp

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
	"unicode"
	"unicode/utf8"

	"myade/internal/agent"
	"myade/internal/intelligentui"
)

const (
	Flag           = "--myade-mcp"
	envPort        = "MYADE_SESSION_PORT"
	envKey         = "MYADE_SESSION_KEY"
	envParent      = "MYADE_SESSION_PROVIDER"
	MaxReply       = 24 << 10
	maxDesignReply = 8 << 20
	linkTimeout    = 8 * time.Minute
)

type Request struct {
	Agent string `json:"agent"`
	Task  string `json:"task"`
}
type Handler func(context.Context, Request) (string, error)

func targets(parent string) []string {
	return slices.DeleteFunc([]string{agent.Codex, agent.Claude}, func(id string) bool { return id == parent })
}
func parse(body []byte, parent string) (Request, error) {
	var args map[string]string
	if json.Unmarshal(body, &args) != nil || len(args) != 2 || !slices.Contains(targets(parent), args["agent"]) {
		return Request{}, errors.New("只能指定另一位受支持的 Agent 和任务正文")
	}
	text := strings.TrimSpace(args["task"])
	if text == "" || len(text) > 4096 || strings.HasPrefix(text, "/") || !utf8.Valid(body) || strings.IndexFunc(text, func(r rune) bool {
		return r != '\n' && r != '\t' && (unicode.IsControl(r) || unicode.Is(unicode.Cf, r))
	}) >= 0 {
		return Request{}, errors.New("请提供不超过 4096 字节的普通文本任务，不能使用命令或控制字符")
	}
	return Request{Agent: args["agent"], Task: text}, nil
}

type Link struct {
	inventoryRead atomic.Bool
	server        *http.Server
	Config        agent.MCPServer
}

// InventoryRead reports whether this session's authenticated stdio child
// actually fetched the desktop inventory. Never infer it from a CLI flag.
func (l *Link) InventoryRead() bool { return l != nil && l.inventoryRead.Load() }

func (l *Link) Close() {
	if l != nil {
		_ = l.server.Close()
	}
}

// New allocates a random loopback port and capability for one native
// session. Tools are still gated on an active turn and a human decision.
func New(parent string, ask Handler) (*Link, error) {
	return NewWithDesign(parent, ask, nil, nil)
}

// NewWithDesign freezes the advertised inventory for one native connection.
// No project path, schema blob or renderer binding goes into the environment.
func NewWithDesign(parent string, ask Handler, tools []DesignTool, design DesignHandler) (*Link, error) {
	return NewWithUI(parent, ask, tools, design, nil)
}

type UIHandler func(context.Context, json.RawMessage) (string, error)

// NewWithUI keeps the same authenticated session-only bridge and tool inventory.
func NewWithUI(parent string, ask Handler, tools []DesignTool, design DesignHandler, render UIHandler) (*Link, error) {
	inv := inventory{Ask: ask != nil, UI: render != nil}
	if design != nil {
		inv.Design = DesignTools(tools)
	}
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	addr := listener.Addr().String()
	key := rand.Text()
	server := &http.Server{ReadTimeout: 5 * time.Second, WriteTimeout: linkTimeout, IdleTimeout: 5 * time.Second, MaxHeaderBytes: 4096}
	link := &Link{server: server}
	server.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.Host != addr || r.Header.Get("Origin") != "" || subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+key)) != 1 {
			http.NotFound(w, r)
			return
		}
		switch {
		case r.URL.Path == "/tools":
			link.inventoryRead.Store(true)
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(inv)
			return
		case r.URL.Path == "/ui" && inv.UI:
			raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, intelligentui.MaxSpec))
			if err != nil {
				http.Error(w, "UI payload too large", http.StatusBadRequest)
				return
			}
			reply, err := render(r.Context(), raw)
			if err != nil {
				http.Error(w, err.Error(), http.StatusConflict)
				return
			}
			if len(reply) > 256 {
				http.Error(w, "UI receipt too large", http.StatusBadGateway)
				return
			}
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			_, _ = io.WriteString(w, reply)
			return
		case r.URL.Path == "/design" && len(inv.Design) > 0:
			var q DesignCall
			raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 256<<10))
			if err != nil || json.Unmarshal(raw, &q) != nil {
				http.Error(w, "设计参数无效", http.StatusBadRequest)
				return
			}
			call, ok := inv.designCall(q.Name, q.Arguments)
			if !ok {
				http.Error(w, "设计工具或参数无效", http.StatusBadRequest)
				return
			}
			result, err := design(r.Context(), call)
			if err != nil {
				http.Error(w, err.Error(), http.StatusConflict)
				return
			}
			if len(result) > maxDesignReply || !json.Valid(result) {
				http.Error(w, "设计结果不可用或过大", http.StatusBadGateway)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write(result)
			return
		case r.URL.Path != "/ask" || !inv.Ask:
			http.NotFound(w, r)
			return
		}
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 32<<10))
		if err != nil {
			http.Error(w, "任务过长", 400)
			return
		}
		req, err := parse(body, parent)
		if err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		result, err := ask(r.Context(), req)
		if err != nil {
			http.Error(w, err.Error(), 409)
			return
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = io.WriteString(w, result)
	})
	go server.Serve(listener)
	link.Config = agent.MCPServer{Name: "myade", DirectTools: true, Command: exe, Args: []string{Flag}, Env: map[string]string{
		envKey: key, envPort: strconv.Itoa(listener.Addr().(*net.TCPAddr).Port), envParent: parent,
	}}
	return link, nil
}

// Stdio only. Never route the desktop capability via a proxy, redirects
// or an address supplied by a tool argument.
func Run() error {
	port, err := strconv.Atoi(os.Getenv(envPort))
	key, parent := os.Getenv(envKey), os.Getenv(envParent)
	if err != nil || port < 1 || port > 65535 || key == "" || parent == "" {
		return errors.New("未绑定 MYade 会话")
	}
	client := http.Client{Transport: &http.Transport{DisableKeepAlives: true}, Timeout: linkTimeout, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	post := func(ctx context.Context, path string, q any, limit int) (json.RawMessage, error) {
		const failure = "MYade 会话已断开或调用超时"
		payload, err := json.Marshal(q)
		if err != nil {
			return nil, errors.New(failure)
		}
		req, err := http.NewRequestWithContext(ctx, "POST", "http://127.0.0.1:"+strconv.Itoa(port)+path, bytes.NewReader(payload))
		if err != nil {
			return nil, errors.New(failure)
		}
		req.Header.Set("Authorization", "Bearer "+key)
		resp, err := client.Do(req)
		if err != nil {
			return nil, errors.New(failure)
		}
		defer resp.Body.Close()
		raw, err := io.ReadAll(io.LimitReader(resp.Body, int64(limit)+1))
		if err != nil || len(raw) > limit {
			return nil, errors.New(failure)
		}
		if resp.StatusCode != 200 {
			return nil, errors.New(strings.TrimSpace(string(raw)))
		}
		return raw, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var inv inventory
	data, err := post(ctx, "/tools", nil, 1<<20)
	if err != nil || json.Unmarshal(data, &inv) != nil {
		return errors.New("无法获取 MYade 会话工具")
	}
	return serveToolsWithUI(os.Stdin, os.Stdout, parent, inv, func(ctx context.Context, q Request) (string, error) {
		ctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
		defer cancel()
		raw, err := post(ctx, "/ask", q, MaxReply)
		return string(raw), err
	}, func(ctx context.Context, q DesignCall) (json.RawMessage, error) {
		return post(ctx, "/design", q, maxDesignReply)
	}, func(ctx context.Context, raw json.RawMessage) (string, error) {
		data, err := post(ctx, "/ui", raw, 1024)
		return string(data), err
	})
}
