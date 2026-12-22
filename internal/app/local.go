package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"myade/internal/agenthost"
	"myade/internal/data"
	"myade/internal/mediastore"
)

// Local display history is independent of provider-native sessions and credentials.
type localSnapshot struct {
	draftPaths    []string            // in-memory only, for explicit reattachments of cached outputs
	Version       int                 `json:"version"`
	Projects      []data.Project      `json:"projects"`
	Conversations []data.Conversation `json:"conversations"`
}
type localStore struct {
	media             *mediastore.Store
	generated         map[string]data.Attachment
	path, preferences string
	pending           chan localBatch
	done              chan struct{}
	err, prefErr      error // owned by the worker until done closes
}

type localBatch struct {
	history *localSnapshot
	ui      *uiSnapshot
	flush   chan error
}

// Keep the latest pending value of each file. Only the UI thread enqueues;
// the worker never reads signals or retains the app.
func (l *localStore) enqueue(next localBatch) {
	select {
	case pending := <-l.pending:
		if next.history == nil {
			next.history = pending.history
		}
		if next.ui == nil {
			next.ui = pending.ui
		}
	default:
	}
	l.pending <- next
}

func (l *localStore) run() {
	defer close(l.done)
	for batch := range l.pending {
		if batch.history != nil {
			l.err = writeLocal(l.path, batch.history)
			if l.err == nil {
				l.collectMedia(batch.history)
			}
		}
		if batch.ui != nil {
			l.prefErr = writeLocal(l.preferences, batch.ui)
		}
		if batch.flush != nil {
			batch.flush <- errors.Join(l.err, l.prefErr)
		}
	}
}

// NewDesktop restores local UI data. Invalid or unrecognized files are left alone.
func NewDesktop() (*App, error) {
	a := New()
	a.phone.ready = true
	host := agenthost.NewHost()
	a.bindHost(host)
	a.readNativeHistory = host.ReadNativeHistory
	a.starting.Set(true)
	root, err := os.UserConfigDir()
	if err != nil {
		return a, err
	}
	dir := filepath.Join(root, "MYade")
	err = a.attachLocal(filepath.Join(dir, "sessions.json"))
	configureMCPLibrary(host, dir)
	if err == nil {
		host.SetMYadeMCP(a.builtInMCPEnabled())
		host.SetIntelligentUI(a.intelligentUIEnabled())
	}
	return a, err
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
	l := &localStore{path: path, preferences: filepath.Join(filepath.Dir(path), "ui-state.json"), pending: make(chan localBatch, 1), done: make(chan struct{})}
	// Only desktop startup with neither history nor preferences is fresh.
	// loadPreferences below overrides this for upgrades and interrupted setup.
	a.setupPending = a.starting.Peek() && errors.Is(err, os.ErrNotExist)
	a.local = l
	a.media = mediastore.New(filepath.Dir(path))
	l.media = a.media
	l.generated = map[string]data.Attachment{}
	l.collectMedia(&localSnapshot{Conversations: a.convs})
	go l.run()
	if err := a.loadPreferences(l.preferences); err != nil {
		a.setupPending = false
		l.preferences = "" // Never overwrite an unknown version, even on quit.
		return fmt.Errorf("读取本地草稿和偏好: %w", err)
	}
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
		c := &state.Conversations[i]
		c.Messages = a.committedMessages(c)
	}
	// The history includes edit tails and every branch, including archives.
	// Also protect generated files deliberately reattached to a draft/queue.
	mark := func(files []data.Attachment) {
		for _, att := range files {
			state.draftPaths = append(state.draftPaths, att.Path)
		}
	}
	mark(a.attachments)
	for _, files := range a.attachmentDrafts {
		mark(files)
	}
	for _, q := range a.queued {
		mark(q.Files)
	}
	for _, edit := range a.edits {
		mark(edit.files)
	}
	l.enqueue(localBatch{history: &state})
}
func (a *App) Close() error {
	if a.closed {
		return nil
	}
	a.closed = true
	if a.voice.engine != nil {
		a.voice.engine.Close()
	}
	if a.phone.link != nil {
		a.phone.link.Close()
	}
	if g := a.onboarding.Peek(); g != nil {
		g.stopDiscovery()
	}
	a.cancelHistoryRead()
	a.designs.release()
	a.sweepPictures()
	a.closePanelResources()
	if a.startupCancel != nil {
		a.startupCancel()
	}
	for _, probe := range a.probes {
		if probe.cancel != nil {
			probe.cancel()
		}
	}
	for _, check := range a.installations {
		if check != nil && check.cancel != nil {
			check.cancel()
		}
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
	a.savePreferences()
	a.local = nil
	close(l.pending)
	<-l.done
	a.media.Close()
	return errors.Join(l.err, l.prefErr)
}
func writeLocal(path string, state any) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".sessions-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, ok := state.(*uiSnapshot); ok {
		var b []byte
		b, err = json.Marshal(state)
		if err == nil && len(b) > maxUIBytes {
			err = errUITooLarge
		}
		if err == nil {
			_, err = f.Write(b)
		}
	} else {
		enc := json.NewEncoder(f)
		enc.SetIndent("", "  ")
		err = enc.Encode(state)
	}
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
