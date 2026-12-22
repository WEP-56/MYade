package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"myade/internal/intelligentui"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type MCPServer struct {
	Name        string            `json:"name"`
	DirectTools bool              `json:"directTools,omitempty"`
	Type        string            `json:"type,omitempty"`
	Command     string            `json:"command,omitempty"`
	Args        []string          `json:"args,omitempty"`
	Env         map[string]string `json:"env,omitempty"`
	URL         string            `json:"url,omitempty"`
	Headers     map[string]string `json:"headers,omitempty"`
}

type Config struct {
	// NativeID is a strict resume request. Never create a session on failure.
	NativeID        string
	consult         bool // private single-turn worker, never inherited from configuration
	env             map[string]string
	Executable, Cwd string
	MCP             []MCPServer
}
type Option struct {
	ID, Label string
	Allow     bool
}
type Approval struct {
	ID, Title, Detail string
	Options           []Option
	Question          bool
	MultiSelect       bool
	NonBlocking       bool
	// FollowUp groups related questions answered by a conversational reply.
	FollowUp string
	Input    *Input
}
type Input struct {
	Placeholder, Prefill string
	Multiline            bool
	Secret               bool
}
type Activity struct {
	EditPaths               []string // Hints only: intersect with local changes, never open these paths.
	ID, Kind, Title, Status string
	Detail                  string
	Input, Output           string
}
type Usage struct {
	ContextUsed, ContextWindow, Total int64
}

type Event struct {
	// Opaque provider metadata; never project onto the visible timeline or text.
	NativeID     string // late binding for providers allocating a session during Prompt
	NativeTurnID string // current turn, for deduplicating native history
	// SteerReady marks the point at which this turn accepts additional text.
	SteerReady bool
	Usage      *Usage
	Recorded   TurnTokens  // per-prompt snapshot, not the context window
	ByModel    ModelTokens // partition of Recorded, never additional usage
	// Status replaces the transient turn label. Notices remain in history.
	Status            string
	Notice            string
	EditorText        *string
	Activity          *Activity
	Media             *Media
	IntelligentUI     *intelligentui.Surface
	Catalog           *Catalog
	Text              string
	Method            string
	Approval          *Approval
	WithdrawnApproval string
}
type Sink func(Event)

type Session interface {
	Prompt(context.Context, string, Sink) error
	Respond(id, option string) error
	Alive() bool
	Close()
}

// NativeSession returns the provider handle, not the local conversation ID.
// A provider which learns the handle during Prompt also emits Event.NativeID.
type NativeSession interface {
	NativeID() string
}

type Driver interface {
	Open(context.Context, Config) (Session, error)
}

type SteerableSession interface {
	// Capture the active turn before handing the blocking write to a worker.
	PrepareSteer(string) func() error
}

type Provider struct {
	ID, Name, Protocol, Command, PathEnv string
	Driver                               Driver
	DocsURL                              string
	Setup                                string
	ResolveCLI                           func() (string, error)
	CheckRuntime                         func(context.Context) error
	Permissions                          []Permission
	Default                              bool
}

// Populated at startup by provider files. The host does not dispatch on IDs.
var providers []Provider

func register(p Provider)   { providers = append(providers, p) }
func Providers() []Provider { return append([]Provider(nil), providers...) }
func Lookup(id string) (Provider, bool) {
	for _, p := range providers {
		if p.ID == id {
			return p, true
		}
	}
	return Provider{}, false
}

// Resolve is passive: it neither starts an agent nor downloads an adapter.
// Overrides are executable paths, deliberately not shell snippets.
func Resolve(id string) (string, error) {
	p, ok := Lookup(id)
	if !ok {
		return "", fmt.Errorf("未注册的 agent：%s", id)
	}
	if p.ResolveCLI != nil {
		return p.ResolveCLI()
	}
	env, name := p.PathEnv, p.Command
	if p := strings.TrimSpace(os.Getenv(env)); p != "" {
		if !filepath.IsAbs(p) {
			return "", fmt.Errorf("%s 必须是绝对路径", env)
		}
		return checkExecutable(p)
	}
	return findExecutable(name)
}

func checkExecutable(p string) (string, error) {
	if !filepath.IsAbs(p) {
		return "", fmt.Errorf("需要绝对可执行文件路径：%s", p)
	}
	st, err := os.Stat(p)
	if err != nil {
		return "", err
	}
	if !st.Mode().IsRegular() {
		return "", fmt.Errorf("不是可执行文件：%s", p)
	}
	return p, nil
}

func findExecutable(name string) (string, error) {
	if p, err := exec.LookPath(name); err == nil && filepath.IsAbs(p) {
		return p, nil
	}
	for _, dir := range extraPaths() {
		if dir == "" || !filepath.IsAbs(dir) {
			continue
		}
		if p, err := exec.LookPath(filepath.Join(dir, name)); err == nil {
			return p, nil
		}
	}
	return "", fmt.Errorf("找不到本机程序 %s", name)
}

// ConfigFromEnv is an opt-in launch configuration, shared by both drivers.
func ConfigFromEnv(id, cwd string) (Config, error) {
	if !filepath.IsAbs(cwd) {
		return Config{}, errors.New("请选择绝对路径的工作目录")
	}
	if st, err := os.Stat(cwd); err != nil || !st.IsDir() {
		return Config{}, fmt.Errorf("工作目录不可用：%s", cwd)
	}
	p, err := Resolve(id)
	if err != nil {
		return Config{}, err
	}
	c := Config{Executable: p, Cwd: cwd}
	if raw := os.Getenv("MYADE_MCP_SERVERS"); raw != "" {
		if err := json.Unmarshal([]byte(raw), &c.MCP); err != nil {
			return Config{}, errors.New("MYADE_MCP_SERVERS 不是有效的 MCP 配置数组")
		}
		seen := map[string]bool{}
		for i := range c.MCP {
			s := &c.MCP[i]
			if s.Name == "" || strings.ContainsAny(s.Name, ".\r\n") || seen[s.Name] {
				return Config{}, errors.New("MCP 名称必须唯一、非空且不含点号或换行")
			}
			if err := s.validate(); err != nil {
				return Config{}, err
			}
			seen[s.Name] = true
		}
	}
	return c, nil
}

const handshakeTimeout = 20 * time.Second
const stopTimeout = 5 * time.Second

// A peer is owned by one UI conversation. Only durable, opaque resume handles leave the adapter.
type session struct {
	rpc        *peer
	serial     sync.Mutex
	mu         sync.Mutex
	sink       Sink
	stopping   bool
	requestNum uint64
	approvals  map[string]pendingApproval
}

type pendingApproval struct {
	id        json.RawMessage
	tool      string
	options   map[string]any
	questions *questionSet
}

func (s *session) Alive() bool {
	select {
	case <-s.rpc.done:
		return false
	default:
		return true
	}
}
func (s *session) Close() { s.rpc.close() }
func (s *session) setSink(f Sink) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sink = f
	s.stopping = false
	if f == nil {
		clear(s.approvals)
	}
}
func (s *session) emit(e Event) {
	s.mu.Lock()
	f := s.sink
	s.mu.Unlock()
	if f != nil {
		f(e)
	}
}
func (s *session) ask(id json.RawMessage, title, detail string, options []Option, mappings map[string]any) bool {
	return s.present(pendingApproval{id: id, options: mappings}, &Approval{Title: title, Detail: detail, Options: options})
}

func (s *session) present(p pendingApproval, a *Approval) bool {
	s.mu.Lock()
	f := s.sink
	if f == nil || s.stopping {
		s.mu.Unlock()
		return false
	}
	if s.approvals == nil {
		s.approvals = map[string]pendingApproval{}
	}
	s.registerCard(p, a)
	s.mu.Unlock()
	f(Event{Approval: a})
	return true
}
func (s *session) registerCard(p pendingApproval, a *Approval) {
	s.requestNum++
	a.ID = fmt.Sprint(s.requestNum)
	s.approvals[a.ID] = p
}
func (s *session) withdraw(id json.RawMessage) {
	s.mu.Lock()
	for key, pending := range s.approvals {
		if string(pending.id) == string(id) {
			delete(s.approvals, key)
			s.mu.Unlock()
			s.emit(Event{WithdrawnApproval: key})
			return
		}
	}
	s.mu.Unlock()
}
func (s *session) Respond(id, option string) error {
	s.mu.Lock()
	if s.stopping {
		s.mu.Unlock()
		return errors.New("回合正在停止，无法继续回答")
	}
	pending, ok := s.approvals[id]
	if pending.questions != nil {
		set := pending.questions
		if err := set.answer(option); err != nil {
			s.mu.Unlock()
			return err
		}
		delete(s.approvals, id)
		if len(set.remaining) > 0 {
			a := set.card()
			s.registerCard(pending, a)
			f := s.sink
			s.mu.Unlock()
			f(Event{Approval: a})
			return nil
		}
		s.mu.Unlock()
		return s.rpc.reply(pending.id, set.result(set.answers))
	}
	result, valid := pending.options[option]
	if ok && valid {
		delete(s.approvals, id)
	}
	s.mu.Unlock()
	if !ok || !valid {
		return errors.New("审批已结束或选项不可用")
	}
	return s.rpc.reply(pending.id, result)
}
