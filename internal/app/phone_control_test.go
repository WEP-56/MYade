package app

import (
	"errors"
	"strings"
	"testing"
	"time"

	"myade/internal/agent"
	"myade/internal/data"
	"myade/internal/phone"
)

func mobileSubmit(t *testing.T, v liveTestUI, cmd phone.Action, want int) {
	t.Helper()
	got := 0
	v.app.post(func() { got = v.app.mobileApply(cmd) })
	v.Frame()
	if got != want {
		t.Fatalf("action status %d, want %d", got, want)
	}
}

func TestMobileSendOwnerAndPermission(t *testing.T) {
	v := newLiveTestUI(t, t.TempDir())
	defer v.Close()
	a := v.app
	run := v.send(t, "原来的会话")
	run.finish(nil)
	v.Frame()
	owner := a.convByID(run.id)
	cid := mobileChatID(owner)
	cmd := phone.Action{ID: cid, Text: "继续这段会话"}
	a.startNewSession(owner.ProjectID)
	a.draft.Set("本地草稿")
	a.permission.Set(data.PermissionAuto)
	v.Frame()
	for _, mode := range []data.PermissionMode{data.PermissionAuto, data.PermissionReview, data.PermissionAcceptEdits} {
		owner.PermissionMode = mode
		if a.mobileReady(owner) {
			t.Fatal("unattended permission")
		}
		mobileSubmit(t, v, cmd, 403)
		if owner.PermissionMode != mode {
			t.Fatal("permission silently changed")
		}
	}
	owner.PermissionMode = data.PermissionSupervised
	a.catalogs[owner.ID] = &agent.Catalog{Permissions: []agent.Permission{agent.PermissionFull}}
	mobileSubmit(t, v, cmd, 403)
	delete(a.catalogs, owner.ID)
	owner.Archived = true
	mobileSubmit(t, v, cmd, 404)
	owner.Archived = false
	owner.BranchPending = true
	mobileSubmit(t, v, cmd, 409)
	owner.BranchPending = false
	mobileSubmit(t, v, phone.Action{ID: cid, Text: "  /model"}, 400)
	dataView, ok := a.mobileReadWith(cid, phone.Access{SendEnabled: true})
	if !ok || !dataView.(mobileDetail).SendReady {
		t.Fatal("idle unavailable")
	}
	if read, _ := a.mobileRead(cid); read.(mobileDetail).SendReady {
		t.Fatal("read-only showed composer")
	}
	v.host.startErr = errors.New("offline")
	mobileSubmit(t, v, cmd, 503)
	v.host.startErr = nil
	before := len(v.host.starts)
	mobileSubmit(t, v, cmd, 200)
	mobileSubmit(t, v, cmd, 409)
	if len(v.host.starts) != before+1 {
		t.Fatal("extra start")
	}
	next := v.host.starts[before]
	if next.id != run.id || next.settings.Permission != agent.PermissionAsk || next.text != cmd.Text || next.cwd != v.root || !next.request.HasHistory {
		t.Fatal("wrong routing")
	}
	if a.activeConv.Peek() != "" || a.draft.Peek() != "本地草稿" || a.permission.Peek() != data.PermissionAuto {
		t.Fatal("changed foreground")
	}
	next.finish(nil)
	v.Frame()
}

func TestMobileApprovalOwnership(t *testing.T) {
	v := newLiveTestUI(t, t.TempDir())
	defer v.Close()
	a := v.app
	run := v.send(t, "测试审批")
	owner := a.convByID(run.id)
	cid := mobileChatID(owner)
	emit := func(id string) {
		run.sink(agent.Event{Approval: &agent.Approval{ID: id, Title: "确认修改", Detail: "更新用户选择的文档", Options: []agent.Option{
			{ID: "accept", Label: "允许本次", Allow: true}, {ID: "decline", Label: "拒绝"}, {ID: "always", Label: "长期允许", Allow: true},
		}}})
		v.Frame()
	}
	emit("req")
	if read, _ := a.mobileRead(cid); len(read.(mobileDetail).Pending) != 0 {
		t.Fatal("read-only approval details")
	}
	get := func() mobilePending {
		r, ok := a.mobileReadWith(cid, phone.Access{ResolveEnabled: true})
		if !ok || len(r.(mobileDetail).Pending) != 1 {
			t.Fatal("pending request missing")
		}
		return r.(mobileDetail).Pending[0]
	}
	p := get()
	if !p.Supported || p.Details != "更新用户选择的文档" || len(p.Choices) != 0 || p.ID == "req" {
		t.Fatal("approval projection")
	}
	cmd := phone.Action{ID: cid, ActionID: p.ID, Decision: "allow"}
	e := &lastMessage(owner).Turn.Entries[0]
	e.Text = "改过的内容"
	mobileSubmit(t, v, cmd, 409)
	e.Text = "更新用户选择的文档"
	a.startNewSession(owner.ProjectID)
	v.Frame()
	cmd.Decision = "always"
	mobileSubmit(t, v, cmd, 400)
	cmd.Decision = "allow"
	mobileSubmit(t, v, cmd, 200)
	mobileSubmit(t, v, cmd, 409)
	expect := func(id, answer string) {
		t.Helper()
		select {
		case got := <-v.host.responses:
			if got != [3]string{run.id, id, answer} {
				t.Fatal(got)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("missing response")
		}
		v.Frame()
	}
	expect("req", "accept")
	emit("req-2")
	cmd.ActionID = get().ID
	cmd.Decision = "deny"
	mobileSubmit(t, v, cmd, 200)
	expect("req-2", "decline")
	if len(v.host.starts) != 1 || a.activeConv.Peek() != "" {
		t.Fatal("approval started a new turn or moved focus")
	}
}

func TestMobileQuestionValidation(t *testing.T) {
	v := newLiveTestUI(t, t.TempDir())
	defer v.Close()
	a := v.app
	run := v.send(t, "测试问答")
	c := a.convByID(run.id)
	ask := func(q agent.Approval) { run.sink(agent.Event{Approval: &q}); v.Frame() }
	ask(agent.Approval{ID: "multi", Question: true, Title: "选择颜色", Input: &agent.Input{}, MultiSelect: true, Options: []agent.Option{{ID: "0", Label: "蓝"}, {ID: "1", Label: "红"}}})
	pending := a.mobileRequests(c)
	if len(pending) != 1 || !pending[0].Supported {
		t.Fatal("missing multiple choice")
	}
	r := pending[0]
	cmd := phone.Action{ID: mobileChatID(c), ActionID: r.ID, Decision: "answer", Answers: &phone.Answers{Choices: []string{"0"}}}
	mobileSubmit(t, v, cmd, 400)
	cmd.Answers.Choices = []string{r.Choices[0].ID, r.Choices[0].ID}
	mobileSubmit(t, v, cmd, 400)
	cmd.Answers.Choices = []string{r.Choices[1].ID, r.Choices[0].ID}
	cmd.Answers.Text = "另外加白色"
	mobileSubmit(t, v, cmd, 200)
	select {
	case got := <-v.host.responses:
		if got != [3]string{run.id, "multi", agent.MultiAnswer([]string{"0", "1"}, "另外加白色")} {
			t.Fatal(got)
		}
	case <-time.After(time.Second):
		t.Fatal("missing multiple answer")
	}
	v.Frame()
	ask(agent.Approval{ID: "secret", Question: true, Title: "secret title", Detail: "secret detail", Input: &agent.Input{Secret: true}})
	ask(agent.Approval{ID: "f", Question: true, FollowUp: "group", Title: "legacy", Input: &agent.Input{}})
	ask(agent.Approval{ID: "oversize", Title: "oversize", Detail: strings.Repeat("x", 9000)})
	ask(agent.Approval{ID: "redacted", Title: "truncated", Detail: "[已隐藏]"})
	for _, req := range a.mobileRequests(c) {
		if req.Supported || req.Details != "" || req.Title != "请在电脑端处理" {
			t.Fatal("unsupported data exposed")
		}
		cmd.ActionID = req.ID
		mobileSubmit(t, v, cmd, 409)
	}
}
