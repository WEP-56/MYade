package app

import (
	"github.com/egoist/mygo/ui"
	"myade/internal/agent"
	"myade/internal/agenthost"
	"myade/internal/data"
	"myade/internal/design"
	"testing"
	"time"
)

func TestCampAnswersInactiveSession(t *testing.T) {
	a := New()
	h := &liveTestHost{Host: agenthost.NewHost(), responses: make(chan [3]string, 2)}
	a.bindHost(h)
	defer a.Close()
	root := t.TempDir()
	a.projects = []data.Project{{ID: "p", Path: root}}
	for _, id := range []string{"other", "owner"} {
		entry := data.TimelineEntry{ID: "same", Kind: data.EntryApproval, Request: data.RequestPending, Title: "是否继续", Choices: []data.TimelineChoice{{ID: "deny", Label: "本次拒绝"}}}
		a.convs = append(a.convs, data.Conversation{ID: id, AgentID: agent.Codex, ProjectID: "p", Messages: []data.Message{{ID: "m", AgentID: agent.Codex, Turn: &data.Turn{State: data.TurnRunning, Entries: []data.TimelineEntry{entry}}}}})
	}
	a.activeConv.Set("other")
	a.draft.Set("原对话草稿")
	tt := ui.NewTester(func() { a.post = ui.Current().Post; a.campActions(design.Derive(a.appearance.Peek()), "owner") }, 900, 700)
	defer tt.Close()
	if err := tt.Click("本次拒绝"); err != nil {
		t.Fatal(err)
	}
	select {
	case r := <-h.responses:
		if r != [3]string{"owner", "same", "deny"} {
			t.Fatal(r)
		}
	case <-time.After(time.Second):
		t.Fatal("missing answer")
	}
	tt.Frame()
	c := a.convByID("owner")
	m := lastMessage(c)
	m.Turn = &data.Turn{State: data.TurnDone, Entries: []data.TimelineEntry{{ID: "q", Kind: data.EntryQuestion, Request: data.RequestPending, Title: "场景", FreeText: true, FollowUp: "batch"}}}
	a.bump(a.convRev)
	tt.Frame()
	if err := tt.Focus("回答 Agent"); err != nil {
		t.Fatal(err)
	}
	tt.Type("确认场景")
	tt.Frame()
	if err := tt.Click("提交回答"); err != nil {
		t.Fatal(err)
	}
	if len(h.starts) != 1 || h.starts[0].id != "owner" || h.starts[0].cwd != root || h.starts[0].text != "以下是对提问的回答：\n\n场景\n确认场景" {
		t.Fatal("followup went to wrong session", tt.Texts())
	}
	if a.activeConv.Peek() != "other" || a.draft.Peek() != "原对话草稿" || !campNeedsYou(a.activeConversation()) {
		t.Fatal("background answer affected foreground chat")
	}
}

func TestCampNewTaskIsolation(t *testing.T) {
	v := newLiveTestUI(t, t.TempDir())
	defer v.Close()
	a := v.app
	a.permission.Set(data.PermissionAuto)
	a.draft.Set("foreground")
	p := a.activeProject()
	task := campDispatch{project: p.ID, path: p.Path, provider: agent.Codex, model: "project-model"}
	a.probes[agent.Codex] = modelProbeState{catalogProject: "other", catalog: &agent.Catalog{Models: []agent.Model{{ID: task.model}}}}
	if a.campCanStart(task) {
		t.Fatal("wrong workspace model")
	}
	task.model = "default"
	if !a.campCreate(task, "新的工作") {
		t.Fatal("not dispatched")
	}
	run := v.host.starts[0]
	if run.settings.Permission != agent.PermissionAsk || run.request.HasHistory || a.draft.Peek() != "foreground" || a.activeConv.Peek() != "" || a.permission.Peek() != data.PermissionAuto {
		t.Fatal("inherited foreground settings")
	}
	target := a.campTargetFor(run.id)
	if a.campContinue(target, "too soon") {
		t.Fatal("concurrent run")
	}
	run.finish(nil)
	v.Frame()
	if !a.campContinue(target, "继续") {
		t.Fatal("idle reply blocked")
	}
	v.host.starts[1].finish(nil)
	v.Frame()
	a.projects[0].Hidden = true
	if a.campContinue(target, "stale") {
		t.Fatal("removed project accepted")
	}
}
