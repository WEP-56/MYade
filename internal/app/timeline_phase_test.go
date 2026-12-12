package app

import (
	"errors"
	"strings"
	"testing"

	"myade/internal/agent"
	"myade/internal/data"
)

func TestRetryCreatesIsolatedAttempt(t *testing.T) {
	v := newLiveTestUI(t, t.TempDir())
	original := v.send(t, "失败后重试")
	original.sink(agent.Event{Text: "失败尝试的部分结果"})
	original.finish(errors.New("连接中断"))
	v.Frame()
	before := *lastMessage(v.app.activeConversation())
	v.click(t, "重试本轮")
	c := v.app.activeConversation()
	if len(c.Messages) != 2 {
		t.Fatalf("retry overwrote history: %+v", c.Messages)
	}
	old, next := c.Messages[0], c.Messages[1]
	if old.ID != before.ID || old.Content != before.Content || old.Turn.Entries[0].Text != "失败尝试的部分结果" {
		t.Fatalf("failed attempt changed: %+v", old)
	}
	if next.ID == old.ID || next.RetryOf != old.ID || next.Content != old.Content || next.AgentID != old.AgentID {
		t.Fatalf("bad retry message: %+v", next)
	}
	if len(v.host.starts) != 2 || v.host.starts[1].text != "失败后重试" {
		t.Fatalf("retry request: %+v", v.host.starts)
	}
	if v.host.starts[1].request.History != nil {
		t.Fatal("first retry unexpectedly received a transcript prefix")
	}
	original.sink(agent.Event{Text: "迟到的旧结果"})
	original.finish(nil)
	v.Frame()
	if strings.Contains(strings.Join(v.Texts(), "|"), "迟到的旧结果") {
		t.Fatal("stale callback changed retried turn")
	}
	retry := v.host.starts[1]
	retry.sink(agent.Event{Text: "新尝试结果"})
	retry.finish(nil)
	v.Frame()
	if lastMessage(c).Turn.State != "done" {
		t.Fatalf("retry did not complete: %+v", lastMessage(c).Turn)
	}
	if len(v.Untracked()) != 0 || len(v.StaticEffects()) != 0 {
		t.Fatalf("reactivity: %v %v", v.Untracked(), v.StaticEffects())
	}
}

func TestDotOpacity(t *testing.T) {
	for _, kind := range []string{"", "read", "search", "edit", "thought", "writing", "fetch", "compact"} {
		for _, ms := range []int64{0, 125, 480, 960, 1490, 1999} {
			for i := 0; i < 9; i++ {
				v := dotOpacity(data.ActivityKind(kind), i, ms)
				if v < .22 || v > 1 {
					t.Fatalf("%s %d %d: %f", kind, ms, i, v)
				}
			}
		}
	}
}

func TestTimelineTextAndPreviewTargets(t *testing.T) {
	parts := sentParts("内容\n> 引用\n> 第二行\n\n```go\nfmt.Println(1)\n```")
	if len(parts) != 3 || parts[0].kind != "text" || parts[1].kind != "quote" || parts[2].kind != "code" {
		t.Fatalf("sent message segments: %+v", parts)
	}
	if got := quotePassage("第一行\n\n> 原始引用"); got != "> 第一行\n>\n> \\> 原始引用" {
		t.Fatalf("quoted passage: %q", got)
	}
	if p := previewOf("https://example.com"); p.kind != "网页" || p.address != "https://example.com" {
		t.Fatalf("URL preview target: %+v", p)
	}
	if p := previewOf("docs/04-chat-timeline.md"); p.kind != "文件" {
		t.Fatalf("file preview target: %+v", p)
	}
	if p := previewOf("javascript:alert(1)"); p.kind != "" {
		t.Fatalf("unexpected non-file/web preview: %+v", p)
	}
}
