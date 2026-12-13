package app

import (
	"testing"

	"myade/internal/agent"
)

func TestForkWhileOriginalEditIsReversible(t *testing.T) {
	v := newLiveTestUI(t, t.TempDir())
	a := v.app
	first := v.send(t, "第一轮")
	first.sink(agent.Event{Text: "第一轮回答"})
	first.finish(nil)
	v.Frame()
	second := v.send(t, "原会话末轮")
	second.sink(agent.Event{Text: "原会话末轮回答"})
	second.finish(nil)
	v.Frame()

	v.click(t, "撤回并编辑消息")
	v.click(t, "确认重新编辑")
	v.clickReplyAction(t, "从此分支：第一轮")
	fork := a.activeConversation()
	if fork == nil || fork.ID == first.id || len(fork.Messages) != 1 || a.editMessage.Peek() != "" || a.draft.Peek() != "" {
		t.Fatal("branch inherited edit state or future messages")
	}
	forkID := fork.ID
	v.click(t, "会话：第一轮")
	if a.draft.Peek() != "原会话末轮" || len(a.activeConversation().Messages) != 1 {
		t.Fatal("forking lost the source's pending edit")
	}
	v.click(t, "放回原处")
	if len(a.activeConversation().Messages) != 2 || len(a.convByID(forkID).Messages) != 1 || len(v.host.starts) != 2 {
		t.Fatal("undo changed the branch or sent an unexpected request")
	}
}
