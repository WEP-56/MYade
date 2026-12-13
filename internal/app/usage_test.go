package app

import (
	"errors"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"myade/internal/agent"
	"myade/internal/data"
	"myade/internal/design"
)

func TestUsageLocalHistory(t *testing.T) {
	a := New()
	now := time.Date(2026, 1, 4, 0, 10, 0, 0, time.FixedZone("UTC+8", 8*3600))
	a.convs = []data.Conversation{{Archived: true, ID: "archived"}, {ID: "hidden", ProjectID: "removed"}, {ID: "legacy", Messages: []data.Message{{Timestamp: "08:23", Turn: &data.Turn{TotalTokens: 999999}}}}}
	count := agent.TurnTokens{Total: 100, Input: 90, Output: 10, Split: true}
	a.recordUsage(&a.convs[0], agent.Codex, now.AddDate(0, 0, -7), count, nil)
	a.recordUsage(&a.convs[0], agent.Codex, now.AddDate(0, 0, -6), count, nil)
	a.recordUsage(&a.convs[0], agent.Codex, now, count, nil)
	a.recordUsage(&a.convs[0], agent.Claude, now, agent.TurnTokens{}, nil)
	a.recordUsage(&a.convs[1], agent.Pi, now.AddDate(0, 0, -29), agent.TurnTokens{Total: 80}, nil)
	a.recordUsage(&a.convs[1], agent.Pi, now.AddDate(-5, 0, 0), count, nil)
	seven := summarizeUsage(a.convs, "", 7, now)
	if seven.totals.Tokens != 200 || seven.totals.Turns != 3 || seven.totals.Reported != 2 || seven.chats != 1 || len(seven.series) != 7 || seven.series[0].total != 100 || seven.series[6].total != 100 {
		t.Fatal(seven)
	}
	thirty := summarizeUsage(a.convs, "", 30, now)
	if thirty.totals.Tokens != 380 || thirty.totals.Split != 3 || thirty.chats != 2 || len(thirty.series) != 30 || thirty.series[0].total != 80 {
		t.Fatal(thirty)
	}
	all := summarizeUsage(a.convs, agent.Pi, 0, now)
	if all.totals.Tokens != 180 || all.chats != 1 || len(all.series) > 30 || all.series[0].total != 100 {
		t.Fatal(all)
	}
}

func TestUsageLiveNavigation(t *testing.T) {
	v := newLiveTestUI(t, t.TempDir())
	a := v.app
	first := v.send(t, "分析数据")
	v.click(t, "展开右侧面板")
	a.draft.Set("未发送的草稿")
	if err := a.attachBitmap(testPicture(t)); err != nil {
		t.Fatal(err)
	}
	path := a.attachments[0].Path
	v.Frame()
	v.click(t, "用量统计")
	v.visible(t, "所选范围内暂无回合记录", true)
	v.visible(t, "收起工作区", false)
	v.Key(ui.Ctrl, ui.KeyPeriod)
	v.Key(ui.Ctrl|ui.Shift, ui.KeyA)
	v.Frame()
	if !a.workspaceOpen.Peek() || a.activeConv.Peek() != first.id || len(v.host.cancels) != 0 {
		t.Fatal("changed underlying chat or workspace")
	}
	for _, n := range []int64{32, 1564, 1564} {
		first.sink(agent.Event{Usage: &agent.Usage{Total: n + 3000}, Recorded: agent.TurnTokens{Total: n, Input: n - 4, Output: 4, Split: true}})
	}
	first.finish(nil)
	v.Frame()
	v.visible(t, "1,564", true)
	v.visible(t, "1,560", true)
	v.click(t, "7 天")
	v.click(t, "Codex")
	v.visible(t, "1,564", true)
	v.click(t, "全部时间")
	v.click(t, "返回对话")
	if a.usageOpen.Peek() || a.draft.Peek() != "未发送的草稿" || len(a.attachments) != 1 || a.attachments[0].Path != path || !a.workspaceOpen.Peek() {
		t.Fatal("lost work on return")
	}
	v.visible(t, "收起工作区", true)
	v.click(t, "用量统计")
	v.click(t, "会话：分析数据")
	if a.usageOpen.Peek() {
		t.Fatal("session did not reopen")
	}
	v.clickReplyAction(t, "从此分支：分析数据")
	v.click(t, "用量统计")
	v.visible(t, "1,564", true)
	if len(a.activeConversation().Usage) > 0 {
		t.Fatal("fork copied usage")
	}
	v.click(t, "新建会话")
	if a.usageOpen.Peek() || a.activeConv.Peek() != "" {
		t.Fatal("new session did not leave usage page")
	}
	run := v.send(t, "重试问题")
	run.finish(errors.New("测试失败"))
	v.Frame()
	v.click(t, "重试本轮")
	v.host.starts[len(v.host.starts)-1].finish(nil)
	v.Frame()
	if len(v.Untracked()) != 0 || len(v.StaticEffects()) != 0 {
		t.Fatal(v.Untracked(), v.StaticEffects())
	}
	if err := a.Close(); err != nil {
		t.Fatal(err)
	}
	restored := newLiveTestUI(t, v.root)
	r := summarizeUsage(restored.app.convs, "", 0, time.Now())
	if r.chats != 2 || r.totals.Turns != 3 || r.totals.Tokens != 1564 || r.totals.Reported != 1 {
		t.Fatal(r)
	}
}

func TestUsageFiltersAndLayout(t *testing.T) {
	v := newLiveTestUI(t, t.TempDir())
	a := v.app
	for i, ag := range data.Agents {
		c := data.Conversation{ID: ag.ID, ProjectID: a.projects[0].ID, Title: ag.Name + " 方案", AgentID: ag.ID}
		for j := range 30 {
			n := int64(((i+1)*(j+2))%17+1) * int64(5-i) * 520
			count := agent.TurnTokens{Total: n, Input: n * 2 / 3, Output: n - n*2/3, Split: true}
			if ag.ID == agent.Antigravity {
				count = agent.TurnTokens{}
			}
			a.recordUsage(&c, ag.ID, time.Now().AddDate(0, 0, -j), count, nil)
		}
		a.convs = append(a.convs, c)
	}
	a.bump(a.convRev)
	ap := a.appearance.Peek()
	ap.Theme = design.SlateDark
	a.appearance.Set(ap)
	v.Frame()
	v.click(t, "用量统计")
	v.visible(t, "150", true)
	v.capture(t, "usage-30")
	v.click(t, "AGY")
	v.visible(t, "已有回合，但 Agent 未上报 Token 用量", true)
	v.visible(t, "— 未上报", true)
	v.capture(t, "usage-unreported")
	v.click(t, "全部 Agent")
	v.click(t, "7 天")
	v.visible(t, "35", true)
	v.click(t, "Pi")
	v.visible(t, "7", true)
	v.capture(t, "usage-7")
	ap.Theme = design.MicaLight
	a.appearance.Set(ap)
	v.Resize(940, 780)
	v.Advance(300 * time.Millisecond)
	v.capture(t, "usage-narrow")
}

func TestUsageEditsAndDelete(t *testing.T) {
	v := newLiveTestUI(t, t.TempDir())
	run := v.send(t, "第一次发送")
	run.sink(agent.Event{Usage: &agent.Usage{Total: 400}, Recorded: agent.TurnTokens{Total: 40}})
	run.finish(nil)
	v.Frame()
	v.click(t, "撤回并编辑消息")
	v.click(t, "确认重新编辑")
	v.click(t, "放回原处")
	v.click(t, "撤回并编辑消息")
	v.click(t, "确认重新编辑")
	v.Key(ui.Cmd, ui.KeyA)
	v.Type("重新发送")
	v.Frame()
	v.click(t, "重发消息")
	revised := v.host.starts[1]
	revised.sink(agent.Event{Usage: &agent.Usage{Total: 10}, Recorded: agent.TurnTokens{Total: 10}})
	revised.finish(nil)
	v.Frame()
	r := summarizeUsage(v.app.convs, "", 0, time.Now())
	if r.totals.Turns != 2 || r.totals.Tokens != 50 || r.chats != 1 {
		t.Fatal(r)
	}
	if err := v.RightClick("会话：重新发送"); err != nil {
		t.Fatal(err)
	}
	v.Frame()
	v.click(t, "删除会话")
	v.click(t, "确认删除会话")
	v.click(t, "用量统计")
	v.visible(t, "所选范围内暂无回合记录", true)
}
