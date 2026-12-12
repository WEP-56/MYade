package app

import (
	"strconv"
	"testing"
	"time"

	"myade/internal/agent"
	"myade/internal/data"
	"myade/internal/design"
)

func TestUsageModelsMigrationAndFilters(t *testing.T) {
	v := newLiveTestUI(t, t.TempDir())
	a := v.app
	ap := a.appearance.Peek()
	ap.Theme = design.SlateDark
	a.appearance.Set(ap)
	v.Frame()
	first := v.send(t, "混合用量")
	c := a.activeConversation()
	today := time.Now()
	c.Usage = []data.UsageDay{{Date: today.Format(time.DateOnly), AgentID: first.provider, Turns: 2, Reported: 2, Split: 2, Tokens: 410, Input: 300, Output: 110}}
	old := c.Usage
	first.sink(agent.Event{Recorded: agent.TurnTokens{Total: 100}, ByModel: agent.ModelTokens{"alpha": {Total: 100}}})
	first.sink(agent.Event{Recorded: agent.TurnTokens{Total: 150, Input: 110, Output: 40, Split: true}, ByModel: agent.ModelTokens{
		"alpha": {Total: 100, Input: 75, Output: 25, Split: true},
		"beta":  {Total: 50, Input: 35, Output: 15, Split: true},
	}})
	first.finish(nil)
	v.Frame()
	if len(old[0].Models) != 0 || old[0].Tokens != 410 {
		t.Fatal("mutated queued R9 snapshot")
	}
	second := v.send(t, "第二轮")
	second.sink(agent.Event{Recorded: agent.TurnTokens{Total: 70}, ByModel: agent.ModelTokens{"default": {Total: 70}}})
	second.finish(nil)
	v.Frame()
	c = a.activeConversation()
	// A model on another agent is not the same row.
	a.recordUsage(c, agent.Pi, today.AddDate(0, 0, -8), agent.TurnTokens{Total: 90}, agent.ModelTokens{"alpha": {Total: 90}})
	a.recordUsage(c, first.provider, today.AddDate(0, 0, -2), agent.TurnTokens{Total: 130, Input: 98, Output: 32, Split: true}, agent.ModelTokens{"alpha": {Total: 130, Input: 98, Output: 32, Split: true}})
	c.Model = "user-selected-after-the-fact"
	r := summarizeUsage(a.convs, "", 30, today)
	if len(r.models) != 5 || r.totals.Tokens != 850 || r.totals.Turns != 6 || r.chats != 1 || !r.models[0].Legacy || r.models[1].ID != "alpha" || r.models[1].Tokens != 230 {
		t.Fatal(r.models, r.totals)
	}
	v.click(t, "用量统计")
	v.visible(t, "旧版未记录模型", true)
	v.visible(t, "模型未上报", true)
	v.visible(t, "user-selected-after-the-fact", false)
	v.visible(t, "default", false)
	v.visible(t, "230", true)
	v.capture(t, "models-migration")
	v.click(t, "7 天")
	v.visible(t, "90", false)
	v.click(t, "Pi")
	v.visible(t, "所选范围内暂无模型记录", true)
	v.click(t, "30 天")
	v.visible(t, "alpha", true)
	v.visible(t, "90", true)
	v.visible(t, "beta", false)
	v.click(t, "Agent 明细")
	v.visible(t, "alpha", false)
	v.click(t, "全部 Agent")
	v.visible(t, "alpha", false)
	v.click(t, "模型明细")
	v.visible(t, "beta", true)
	if len(v.Untracked())+len(v.StaticEffects()) > 0 {
		t.Fatal(v.Untracked(), v.StaticEffects())
	}
	if err := a.Close(); err != nil {
		t.Fatal(err)
	}
	reopened := newLiveTestUI(t, v.root)
	got := summarizeUsage(reopened.app.convs, first.provider, 30, today)
	if got.totals.Tokens != 760 || len(got.models) != 4 || got.models[0].Tokens != 410 || got.models[1].Tokens != 230 {
		t.Fatal(got.models)
	}
}

func TestUsageModelPartition(t *testing.T) {
	all := agent.TurnTokens{Total: 90, Input: 70, Output: 20, Split: true}
	rows := appendModels(data.UsageDay{}, all, agent.ModelTokens{"part": {Total: 60, Input: 50, Output: 10, Split: true}})
	if len(rows) != 2 || rows[1].ID != "" || rows[1].Tokens != 30 || rows[1].Input != 20 || rows[1].Output != 10 {
		t.Fatal(rows)
	}
	rows = appendModels(data.UsageDay{}, all, agent.ModelTokens{"a": {Total: 50}, "b": {Total: 50}})
	if len(rows) != 1 || rows[0].ID != "" || rows[0].Tokens != 90 {
		t.Fatal(rows)
	}
}

func TestUsageModelPagination(t *testing.T) {
	v := newLiveTestUI(t, t.TempDir())
	a := v.app
	c := data.Conversation{ID: "large", AgentID: agent.Codex, ProjectID: a.projects[0].ID, Title: "分模型明细"}
	for i := range 9 {
		n := agent.TurnTokens{Total: int64(12 - i)}
		a.recordUsage(&c, agent.Codex, time.Now(), n, agent.ModelTokens{"model-" + strconv.Itoa(i): n})
	}
	a.convs = append(a.convs, c)
	a.bump(a.convRev)
	v.Resize(1280, 1080)
	v.Frame()
	v.click(t, "用量统计")
	v.visible(t, "model-8", false)
	v.click(t, "下一页模型")
	v.visible(t, "model-8", true)
	v.click(t, "上一页模型")
	v.visible(t, "model-0", true)
}
