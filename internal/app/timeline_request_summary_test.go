package app

import (
	"testing"

	"myade/internal/data"
)

func TestTimelineRequestSummaryOutcomes(t *testing.T) {
	for _, c := range []struct {
		kind         data.EntryKind
		answer, want string
		allow, deny  bool
	}{
		{data.EntryApproval, "允许一次", "仅允许这次", true, false},
		{data.EntryApproval, "始终允许 · metadata", "始终允许", true, false},
		{data.EntryApproval, "拒绝", "已拒绝", false, true},
		{data.EntryApproval, "继续", "已允许", true, false},
		{data.EntryQuestion, "private long answer", "已回答", false, false},
		{data.EntryQuestion, "已取消", "已取消", false, false},
	} {
		e := data.TimelineEntry{Kind: c.kind, Request: data.RequestAnswered, Answer: c.answer, Choices: []data.TimelineChoice{{Label: "继续", Allow: true}}}
		got, allow, deny := requestOutcome(e)
		if got != c.want || allow != c.allow || deny != c.deny || !settledRequest(e) {
			t.Fatalf("%s: got %q %v %v", c.answer, got, allow, deny)
		}
		for _, state := range []data.RequestState{data.RequestPending, data.RequestSending, data.RequestExpired, ""} {
			e.Request = state
			if settledRequest(e) {
				t.Fatalf("%q rendered settled", state)
			}
		}
	}
	e := data.TimelineEntry{Kind: data.EntryQuestion, Title: "请输入密码 secret", Text: "do not preview", Answer: "do not preview"}
	if got := requestSummary(e); got != "Agent 提问" {
		t.Fatal(got)
	}
	e.Title = "怎样验证这次修订？"
	if got := requestSummary(e); got != e.Title {
		t.Fatal(got)
	}
	e.Secret = true
	if got := requestSummary(e); got != "Agent 提问" {
		t.Fatal(got)
	}
}
