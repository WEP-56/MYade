package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sync"

	"myade/internal/agenthost"
	"myade/internal/data"
)

// Local display history is independent of provider-native sessions and credentials.
type localSnapshot struct {
	Version       int                 `json:"version"`
	Projects      []data.Project      `json:"projects"`
	Conversations []data.Conversation `json:"conversations"`
}
type localStore struct {
	path    string
	pending chan localSnapshot
	done    chan struct{}
	mu      sync.Mutex
	err     error
}

// NewDesktop restores local UI data. Invalid or unrecognized files are left alone.
func NewDesktop() (*App, error) {
	a := New()
	a.bindHost(agenthost.NewHost())
	a.starting.Set(true)
	root, err := os.UserConfigDir()
	if err != nil {
		return a, err
	}
	return a, a.attachLocal(filepath.Join(root, "MYade", "sessions.json"))
}
func (a *App) attachLocal(path string) error {
	b, err := os.ReadFile(path)
	if err == nil {
		var state localSnapshot
		if err = json.Unmarshal(b, &state); err != nil {
			return fmt.Errorf("读取本地会话: %w", err)
		}
		if state.Version != 1 {
			return fmt.Errorf("不支持本地会话版本 %d", state.Version)
		}
		a.projects, a.convs = state.Projects, state.Conversations
		for i := range a.convs {
			for j := range a.convs[i].Messages {
				m := &a.convs[i].Messages[j]
				if m.AgentID == "" {
					m.AgentID = a.convs[i].AgentID
				}
				if m.Turn != nil && m.Turn.State == data.TurnRunning {
					m.Turn = settledTurn(m.Turn, false)
				} else if m.Turn != nil {
					for k, e := range m.Turn.Entries {
						if e.Request == data.RequestPending || e.Request == data.RequestSending {
							m.Turn.Entries[k].Request = data.RequestExpired
						}
					}
				}
			}
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	l := &localStore{path: path, pending: make(chan localSnapshot, 1), done: make(chan struct{})}
	a.local = l
	go func() {
		defer close(l.done)
		for state := range l.pending {
			err := writeLocal(l.path, state)
			l.mu.Lock()
			l.err = err
			l.mu.Unlock()
		}
	}()
	return nil
}
func (a *App) saveLocal() {
	l := a.local
	if l == nil {
		return
	}
	state := localSnapshot{Version: 1, Projects: slices.Clone(a.projects), Conversations: slices.Clone(a.convs)}
	for i := range state.Conversations {
		// Canvas replaces slices atomically on the UI thread; the message slice is
		// cloned before append can reuse its backing array.
		state.Conversations[i].Messages = slices.Clone(state.Conversations[i].Messages)
	}
	select {
	case <-l.pending:
	default:
	}
	l.pending <- state
}
func (a *App) Close() error {
	if a.closed {
		return nil
	}
	a.closed = true
	a.sweepPictures()
	a.closePanelResources()
	if a.startupCancel != nil {
		a.startupCancel()
	}
	if a.host != nil {
		a.host.Close()
		for i := range a.convs {
			if m := lastMessage(&a.convs[i]); m != nil && m.Turn != nil && m.Turn.State == data.TurnRunning {
				m.Turn = settledTurn(m.Turn, false)
			}
		}
		a.saveLocal()
	}
	l := a.local
	if l == nil {
		return nil
	}
	a.local = nil
	close(l.pending)
	<-l.done
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.err
}
func writeLocal(path string, state localSnapshot) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".sessions-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	enc := json.NewEncoder(f)
	enc.SetIndent("", "  ")
	err = enc.Encode(state)
	if err == nil {
		err = f.Sync()
	}
	ce := f.Close()
	if err != nil {
		return err
	}
	if ce != nil {
		return ce
	}
	return os.Rename(f.Name(), path)
}
