package agent

import (
	"bytes"
	"encoding/json"
	"testing"
)

type codexReplies struct{ bytes.Buffer }

func (*codexReplies) Close() error { return nil }

func TestCodexQuestions(t *testing.T) {
	var replies codexReplies
	s := &codexSession{thread: "t", turn: &codexTurn{id: "run"}}
	s.rpc = newPeer(&process{in: &replies}, "")
	var events []Event
	s.setSink(func(e Event) { events = append(events, e) })
	for range 2 {
		s.handle(wire{Method: "item/completed", Params: json.RawMessage(`{"threadId":"t","turnId":"run","item":{"type":"agentMessage","delivery":"async","id":"ask","text":"重复文本","questions":[{"title":"选择","options":["A","B"]},{"title":"理由"}]}}`)})
	}
	if len(events) != 2 || events[0].Approval == nil || events[1].Approval == nil {
		t.Fatalf("wrong cards %+v", events)
	}
	a, b := events[0].Approval, events[1].Approval
	if a.FollowUp == "" || a.FollowUp != b.FollowUp || a.ID == b.ID || a.Input == nil || b.Input == nil || len(a.Options) != 2 || a.Options[1].Label != "B" {
		t.Fatal("incomplete async question group")
	}
	s.handle(wire{Method: "item/completed", Params: json.RawMessage(`{"threadId":"t","turnId":"run","item":{"type":"agentMessage","delivery":"async","id":"invalid","text":"原始问题","questions":[{"title":"选择","options":[" "]}]}}`)})
	if len(events) != 3 || events[2].Text != "原始问题" {
		t.Fatal("malformed question hid fallback text")
	}

	ask := func(id int) *Approval {
		s.handle(wire{Method: "item/tool/requestUserInput", ID: raw(id), Params: json.RawMessage(`{"threadId":"t","turnId":"run","isBlocking":false,"questions":[{"id":"one","question":"选择","options":[{"label":"甲"},{"label":"乙"}]},{"id":"two","question":"原因","isOther":true}]}`)})
		return events[len(events)-1].Approval
	}
	first := ask(10)
	if !first.NonBlocking || first.Input != nil || s.Respond(first.ID, "value:invalid") == nil {
		t.Fatal("invalid free text accepted")
	}
	if err := s.Respond(first.ID, "1"); err != nil || replies.Len() != 0 {
		t.Fatalf("premature reply %v", err)
	}
	second := events[len(events)-1].Approval
	if err := s.Respond(second.ID, "value:自填"); err != nil {
		t.Fatal(err)
	}
	if got := replies.String(); got != `{"id":10,"result":{"answers":{"one":{"answers":["乙"]},"two":{"answers":["自填"]}}}}`+"\n" {
		t.Fatal(got)
	}
	replies.Reset()
	if err := s.Respond(ask(11).ID, "cancel"); err != nil || replies.String() != `{"id":11,"result":{"answers":{}}}`+"\n" {
		t.Fatalf("cancel %v %s", err, replies.String())
	}
	pending := ask(12)
	s.handle(wire{Method: "serverRequest/resolved", Params: json.RawMessage(`{"threadId":"t","requestId":12}`)})
	if events[len(events)-1].WithdrawnApproval != pending.ID || s.Respond(pending.ID, "0") == nil {
		t.Fatal("withdrawn question still active")
	}
}
