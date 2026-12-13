package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"myade/internal/agent"
	"myade/internal/data"
	"myade/internal/design"
)

func boardThread(id, project, provider string, state data.TurnState) data.Conversation {
	return data.Conversation{ID: id, Title: "会话 " + id, ProjectID: project, AgentID: provider, Messages: []data.Message{
		{ID: "m-" + id, Role: "user", AgentID: provider, Content: "检查最近的修改", Timestamp: "10:24", Turn: &data.Turn{State: state}},
	}}
}

func TestOverviewExclusiveGroups(t *testing.T) {
	a := New()
	a.projects = []data.Project{{ID: "p", Name: "Tests"}, {ID: "hidden", Hidden: true}}
	a.convs = []data.Conversation{
		boardThread("waiting", "p", agent.Codex, data.TurnRunning),
		boardThread("working", "p", agent.Codex, data.TurnRunning),
		boardThread("done", "p", agent.Codex, data.TurnDone),
		boardThread("failed", "p", agent.Codex, data.TurnFailed),
		boardThread("stopped", "p", agent.Codex, data.TurnStopped),
		boardThread("hidden", "hidden", agent.Codex, data.TurnDone),
		boardThread("archived", "p", agent.Codex, data.TurnDone),
		boardThread("followup", "p", agent.Pi, data.TurnDone),
		{ID: "empty", ProjectID: "p", AgentID: agent.Pi},
	}
	a.convs[6].Archived = true
	lastMessage(&a.convs[0]).Turn.Entries = []data.TimelineEntry{{Kind: data.EntryApproval, Request: data.RequestPending}, {Kind: data.EntryQuestion, Request: data.RequestSending}}
	lastMessage(&a.convs[7]).Turn.Entries = []data.TimelineEntry{{Kind: data.EntryQuestion, Request: data.RequestPending, FollowUp: "followup", NonBlocking: true}}
	a.setEnabledAgents(map[string]bool{agent.Codex: true})
	rows := a.campTasks(campIdle{})
	if len(rows) != 6 || rows[0].group != campWaiting || rows[1].group != campWorking || rows[2].group != campDone || rows[3].badge != "失败" || rows[4].badge != "已停止" || rows[5].group != campWaiting {
		t.Fatal(rows)
	}
	counts := a.campAgents(rows)
	if len(counts) != 1 || counts[0].Needs != 1 || counts[0].Working != 1 || counts[0].Done != 3 {
		t.Fatal(counts)
	}
}

func TestOverviewSidebarAndSession(t *testing.T) {
	v := newLiveTestUI(t, t.TempDir())
	defer v.Close()
	a := v.app
	ap := a.appearance.Peek()
	ap.Theme = design.SlateDark
	a.appearance.Set(ap)
	v.Frame()
	run := v.send(t, "整理应用图标和启动流程")
	run.sink(agent.Event{Approval: &agent.Approval{ID: "style", Title: "选择新图标的底色", Question: true, Input: &agent.Input{}, Options: []agent.Option{{ID: "0", Label: "深色"}, {ID: "1", Label: "浅色"}}}})
	v.Frame()
	a.draft.Set("保留聊天草稿")
	p := a.activeProjectID()
	a.convs = append(a.convs, boardThread("working", p, agent.Pi, data.TurnRunning), boardThread("done", p, agent.Pi, data.TurnDone))
	a.bump(a.convRev)
	v.Resize(1440, 1200)
	click := func(name string) { t.Helper(); v.click(t, name); v.Advance(300 * time.Millisecond) }
	has := func(name string, want bool) {
		t.Helper()
		if _, ok := v.Find(name); ok != want {
			t.Fatalf("%s present=%v, want %v: %v", name, ok, want, v.Texts())
		}
	}
	click(overviewTab)
	if a.extensionTab.Peek() != overviewTab {
		t.Fatal("not on board")
	}
	row := "会话任务：" + run.id
	jump := "查看会话：" + run.id
	has(row, true)
	has(jump, false)
	has("会话任务：working", false)
	has("会话任务：done", false)
	lastY := float32(0)
	for _, name := range []string{"需要你", "工作中", "已完成"} {
		r, ok := v.Find(name)
		if !ok || r.Y <= lastY {
			t.Fatal("group order", name, r)
		}
		lastY = r.Y
	}
	v.capture(t, "overview-main")
	click("工作中")
	has("会话任务：working", true)
	click("已完成")
	has("会话任务：done", true)
	click("筛选：Pi")
	has(row, false)
	has("会话任务：working", true)
	click("筛选：全部")
	has(row, true)
	click("需要你")
	has(row, false)
	click("需要你")
	if err := v.Focus(row); err != nil {
		t.Fatal(err)
	}
	v.Key(0, ui.KeyEnter)
	v.Advance(300 * time.Millisecond)
	has(jump, true)
	v.visible(t, "选择新图标的底色", true)
	v.capture(t, "overview-prompt")
	if err := v.Focus("回答 Agent"); err != nil {
		t.Fatal(err)
	}
	v.Type("暖灰色")
	// Stream updates must not tear down nested request controls or lose focus.
	a.bump(a.convRev)
	v.Frame()
	v.Type("背景")
	v.Frame()
	if field, ok := v.AccessNamed("回答 Agent"); !ok || field.Value != "暖灰色背景" {
		t.Fatalf("lost inline answer: %v", field)
	}
	click(jump)
	if a.libraryOpen() || a.activeConv.Peek() != run.id || a.draft.Peek() != "保留聊天草稿" || len(v.host.starts) != 1 {
		t.Fatal("navigation touched composer or provider")
	}
	click(overviewTab)
	v.SetReduceMotion(true)
	v.SetScale(1.25)
	v.Resize(960, 600)
	v.Advance(500 * time.Millisecond)
	v.capture(t, "overview-compact")
	r, ok := v.Find(row)
	if !ok || r.X < 0 || r.X+r.W > 960 || r.Y+r.H > 600 {
		t.Fatal("compact row clipped", r)
	}
	if len(v.Untracked()) != 0 || len(v.OwnedWrites()) != 0 || len(v.StaticEffects()) != 0 {
		t.Fatal(v.Untracked(), v.OwnedWrites(), v.StaticEffects())
	}
}
