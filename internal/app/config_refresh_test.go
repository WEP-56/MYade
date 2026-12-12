package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"myade/internal/agent"
)

type countedConfigHost struct {
	*liveTestHost
	checks atomic.Int32
}

func (h *countedConfigHost) InspectConfig(id, cwd string) agent.ConfigRevision {
	h.checks.Add(1)
	return h.Host.InspectConfig(id, cwd)
}

func waitProbe(t *testing.T, v liveTestUI) {
	t.Helper()
	until := time.Now().Add(3 * time.Second)
	for v.app.modelProbe().loading {
		if time.Now().After(until) {
			t.Fatal("discovery did not finish")
		}
		runtime.Gosched()
		v.Frame()
	}
}

func TestConfigRefreshPickerOnlyOnDemand(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("CODEX_HOME", home)
	v := newLiveTestUI(t, t.TempDir())
	h := &countedConfigHost{liveTestHost: v.host}
	v.app.host = h
	var reads atomic.Int32
	entered, release := make(chan struct{}), make(chan struct{})
	h.catalogRead = func(ctx context.Context, id string) (agent.Catalog, error) {
		if id != agent.Codex {
			t.Error("probed idle provider")
		}
		name := "旧目录"
		switch reads.Add(1) {
		case 2:
			close(entered)
			select {
			case <-release:
			case <-ctx.Done():
				return agent.Catalog{}, ctx.Err()
			}
			return agent.Catalog{}, errors.New("transient failure")
		case 3:
			name = "新目录"
		}
		return agent.Catalog{Models: []agent.Model{{ID: "my-model", Label: name}}}, nil
	}
	const picker = "选择 Agent、模型与思考强度"
	closeMenu := func() { v.Key(0, ui.KeyEscape); v.Frame() }
	v.click(t, picker)
	waitProbe(t, v)
	v.click(t, "旧目录")
	closeMenu()
	if h.checks.Load() != 2 || reads.Load() != 1 {
		t.Fatal("unexpected initial discovery count")
	}
	v.click(t, picker)
	waitProbe(t, v)
	closeMenu()
	if h.checks.Load() != 3 || reads.Load() != 1 {
		t.Fatal("unchanged menu started CLI or missed check")
	}
	if err := os.WriteFile(filepath.Join(home, "config.toml"), []byte("fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	v.Advance(time.Minute)
	if h.checks.Load() != 3 || reads.Load() != 1 {
		t.Fatal("idle work ran")
	}
	if err := v.Focus("会话内容"); err != nil {
		t.Fatal(err)
	}
	v.Type("保留草稿")
	v.Frame()
	v.click(t, picker)
	select {
	case <-entered:
	case <-time.After(3 * time.Second):
		t.Fatal("file change did not trigger a read")
	}
	v.app.probeModels()
	v.visible(t, "旧目录", true)
	v.visible(t, "正在读取模型", false)
	if !v.app.canCreateSession() {
		t.Fatal("refresh blocked send despite cached catalog")
	}
	close(release)
	waitProbe(t, v)
	v.visible(t, "刷新失败", true)
	if v.app.draftModel.Peek() != "my-model" || v.app.draft.Peek() != "保留草稿" || reads.Load() != 2 {
		t.Fatal("refresh lost selection, draft or coalescing")
	}
	closeMenu()
	v.click(t, picker)
	waitProbe(t, v)
	v.visible(t, "新目录", true)
	closeMenu()
	if reads.Load() != 3 || v.app.draftModel.Peek() != "my-model" {
		t.Fatal("retry failed")
	}
	if len(v.Untracked()) != 0 || len(v.StaticEffects()) != 0 {
		t.Fatal(v.Untracked(), v.StaticEffects())
	}
}

func TestConfigRefreshDoesNotMaskNewCatalog(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("CODEX_HOME", home)
	v := newLiveTestUI(t, t.TempDir())
	var reads atomic.Int32
	config := filepath.Join(home, "config.toml")
	v.host.catalogRead = func(ctx context.Context, id string) (agent.Catalog, error) {
		name := "最初"
		switch reads.Add(1) {
		case 2:
			if err := os.WriteFile(config, []byte("second edit"), 0600); err != nil {
				return agent.Catalog{}, err
			}
			name = "过期"
		case 3:
			name = "最终目录"
		}
		return agent.Catalog{Models: []agent.Model{{ID: "stable", Label: name}}}, nil
	}
	v.app.probeModels()
	waitProbe(t, v)
	run := v.send(t, "test")
	run.sink(agent.Event{Catalog: &agent.Catalog{Models: []agent.Model{{ID: "stable", Label: "会话旧目录"}}}})
	run.finish(nil)
	v.Frame()
	if err := os.WriteFile(config, []byte("first"), 0600); err != nil {
		t.Fatal(err)
	}
	v.click(t, "选择 Agent、模型与思考强度")
	waitProbe(t, v)
	v.visible(t, "最终目录", true)
	v.visible(t, "会话旧目录", false)
	if reads.Load() != 3 || v.app.activeConv.Peek() != run.id || len(v.host.starts) != 1 {
		t.Fatal("missed concurrent edit, session change or duplicate turn")
	}
}
