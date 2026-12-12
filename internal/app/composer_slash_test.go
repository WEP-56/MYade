package app

import (
	"context"
	"runtime"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"myade/internal/agent"
	"myade/internal/data"
)

func waitSlash(t *testing.T, v liveTestUI) {
	t.Helper()
	for end := time.Now().Add(3 * time.Second); v.app.modelProbe().loading; {
		if time.Now().After(end) {
			t.Fatal("catalog did not settle")
		}
		runtime.Gosched()
		v.Frame()
	}
	v.Frame()
}

func TestSlashPanelColdKeyboard(t *testing.T) {
	v := newLiveTestUI(t, t.TempDir())
	a := v.app
	var count atomic.Int32
	v.host.catalogRead = func(_ context.Context, id string) (agent.Catalog, error) {
		count.Add(1)
		commands := []agent.Command{{Name: "$explain", Description: "解释项目中的代码"}, {Name: "$test", Description: "为已有代码补充测试"}, {Name: "$build", Description: "Build the project"}, {Name: "$review", Description: "Check the current changes"}, {Name: "$docs", Description: "Build documentation"}, {Name: "$layout", Description: "调整布局"}}
		if id == agent.Pi {
			commands = []agent.Command{{Name: "write:brief", Description: "生成摘要", Hint: "<file>"}, {Name: "review", Description: "审查改动"}}
		}
		return agent.Catalog{Models: []agent.Model{{ID: "fake", Label: "Fake"}}, Commands: commands}, nil
	}
	if err := v.Focus("会话内容"); err != nil {
		t.Fatal(err)
	}
	v.Type("/")
	v.Frame()
	waitSlash(t, v)
	if count.Load() != 1 {
		t.Fatalf("cold /: %d reads", count.Load())
	}
	v.visible(t, "/$explain", true)
	v.capture(t, "slash-cold")
	v.Resize(940, 780)
	v.Advance(250 * time.Millisecond)
	v.capture(t, "slash-narrow")
	v.Key(0, ui.KeyUp)
	v.Frame()
	v.visible(t, "/myade:usage", true)
	v.Key(0, ui.KeyDown)
	v.Frame()
	v.visible(t, "/$test", true)
	v.Type("ex")
	v.Frame()
	if count.Load() != 1 {
		t.Fatal("probed on typing")
	}
	v.Key(0, ui.KeyEscape)
	v.Frame()
	if a.draft.Peek() != "/ex" {
		t.Fatal("escape modified draft")
	}
	v.visible(t, "/$explain", false)
	v.Type("p")
	v.Frame()
	v.Key(0, ui.KeyTab)
	v.Frame()
	if a.draft.Peek() != "/$explain " || len(v.host.starts) != 0 {
		t.Fatal("Tab did not insert", a.draft.Peek())
	}
	v.Key(ui.Cmd, ui.KeyA)
	v.Type("/")
	v.Frame()
	a.chooseAgent(agent.Pi)
	v.Frame()
	waitSlash(t, v)
	v.visible(t, "/$explain", false)
	v.visible(t, "/review", true)
	v.capture(t, "slash-pi")
	if err := v.Focus("会话内容"); err != nil {
		t.Fatal(err)
	}
	v.Key(0, ui.KeyDown)
	v.Key(0, ui.KeyEnter)
	v.Frame()
	if a.draft.Peek() != "/review " || len(v.host.starts) != 0 {
		t.Fatal("Enter must insert only", a.draft.Peek())
	}
	v.Type("example.go")
	v.Key(0, ui.KeyEnter)
	v.Frame()
	if len(v.host.starts) != 1 || v.host.starts[0].provider != agent.Pi || v.host.starts[0].text != "/review example.go" {
		t.Fatal("wrong command sent", v.host.starts)
	}
}

func TestSlashLocalActions(t *testing.T) {
	v := newLiveTestUI(t, t.TempDir())
	if err := v.Focus("会话内容"); err != nil {
		t.Fatal(err)
	}
	v.Type("/model")
	v.Frame()
	waitSlash(t, v)
	v.Key(0, ui.KeyEnter)
	v.Frame()
	if v.app.draft.Peek() != "/myade:model " || v.app.modelOpen.Peek() {
		t.Fatal("should only insert")
	}
	v.Key(0, ui.KeyEnter)
	v.Frame()
	if !v.app.modelOpen.Peek() || len(v.host.starts) != 0 || v.app.draft.Peek() != "" {
		t.Fatal("model picker did not open locally")
	}
	v.Key(0, ui.KeyEscape)
	v.Frame()
	if err := v.Focus("会话内容"); err != nil {
		t.Fatal(err)
	}
	v.Type("/usage")
	v.Frame()
	v.click(t, "插入命令 /myade:usage")
	if v.app.usageOpen.Peek() {
		t.Fatal("opened usage on selection")
	}
	v.Key(0, ui.KeyEnter)
	v.Frame()
	if !v.app.usageOpen.Peek() || len(v.host.starts) != 0 {
		t.Fatal("local action leaked to model")
	}
}

func TestSlashLiveGuard(t *testing.T) {
	v := newLiveTestUI(t, t.TempDir())
	first := v.send(t, "no replay into command")
	first.sink(agent.Event{Catalog: &agent.Catalog{Commands: []agent.Command{{Name: "review"}}}})
	first.sink(agent.Event{SteerReady: true})
	v.Frame()
	if err := v.Focus("会话内容"); err != nil {
		t.Fatal(err)
	}
	v.Type("/review")
	v.Frame()
	v.Key(0, ui.KeyEnter)
	v.Frame()
	if v.app.draft.Peek() != "/review" || len(v.host.responses) > 0 {
		t.Fatal("steered slash command")
	}
	first.finish(nil)
	v.Frame()
	v.Key(0, ui.KeyEnter)
	v.Frame()
	if v.app.draft.Peek() != "/review " {
		t.Fatal(v.app.draft.Peek())
	}
	v.app.attachments = []data.Attachment{{Path: "file.txt"}}
	v.Key(0, ui.KeyEnter)
	v.Frame()
	if v.app.draft.Peek() != "/review " || len(v.host.starts) != 1 {
		t.Fatal("appended files as arguments")
	}
	v.app.attachments = nil
	v.Key(ui.Cmd, ui.KeyA)
	v.Type("/missing arg")
	v.Key(0, ui.KeyEnter)
	v.Frame()
	if v.app.draft.Peek() != "/missing arg" || len(v.host.starts) != 1 {
		t.Fatal("sent unadvertised command")
	}
	v.Key(ui.Cmd, ui.KeyA)
	v.Type("/review main.go")
	v.Key(0, ui.KeyEnter)
	v.Frame()
	if len(v.host.starts) != 2 || v.host.starts[1].request.History != nil || v.host.starts[1].text != "/review main.go" {
		t.Fatal("history mixed with command", v.host.starts)
	}
}
