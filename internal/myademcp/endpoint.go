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
	"time"
	"unicode"
	"unicode/utf8"

	"myade/internal/agent"
)

const (
	Flag      = "--myade-mcp"
	envPort   = "MYADE_SESSION_PORT"
	envKey    = "MYADE_SESSION_KEY"
	envParent = "MYADE_SESSION_PROVIDER"
	MaxReply  = 24 << 10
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
	server *http.Server
	Config agent.MCPServer
}

func (l *Link) Close() {
	if l != nil {
		_ = l.server.Close()
	}
}

// New allocates a random loopback port and capability for one native
// session. Tools are still gated on an active turn and a human decision.
func New(parent string, ask Handler) (*Link, error) {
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
	server := &http.Server{ReadTimeout: 5 * time.Second, WriteTimeout: 3 * time.Minute, IdleTimeout: 5 * time.Second, MaxHeaderBytes: 4096}
	server.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.Host != addr || r.URL.Path != "/ask" || r.Header.Get("Origin") != "" || subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+key)) != 1 {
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
	return &Link{server: server, Config: agent.MCPServer{Name: "myade", Command: exe, Args: []string{Flag}, Env: map[string]string{
		envKey: key, envPort: strconv.Itoa(listener.Addr().(*net.TCPAddr).Port), envParent: parent,
	}}}, nil
}

// Stdio only. Never route the desktop capability via a proxy, redirects
// or an address supplied by a tool argument.
func Run() error {
	port, err := strconv.Atoi(os.Getenv(envPort))
	key, parent := os.Getenv(envKey), os.Getenv(envParent)
	if err != nil || port < 1 || port > 65535 || key == "" || parent == "" {
		return errors.New("未绑定 MYade 会话")
	}
	client := http.Client{Transport: &http.Transport{DisableKeepAlives: true}, Timeout: 3 * time.Minute, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	return serve(os.Stdin, os.Stdout, parent, func(ctx context.Context, q Request) (string, error) {
		const failure = "MYade 会话已断开或调用超时"
		payload, _ := json.Marshal(q)
		req, err := http.NewRequestWithContext(ctx, "POST", "http://127.0.0.1:"+strconv.Itoa(port)+"/ask", bytes.NewReader(payload))
		if err != nil {
			return "", errors.New(failure)
		}
		req.Header.Set("Authorization", "Bearer "+key)
		resp, err := client.Do(req)
		if err != nil {
			return "", errors.New(failure)
		}
		defer resp.Body.Close()
		raw, err := io.ReadAll(io.LimitReader(resp.Body, MaxReply+1))
		if err != nil || len(raw) > MaxReply {
			return "", errors.New(failure)
		}
		if resp.StatusCode != 200 {
			return "", errors.New(strings.TrimSpace(string(raw)))
		}
		return string(raw), nil
	})
}
