package agent

import (
	"encoding/json"
	"testing"
)

func TestTokenMeterSnapshotsAndMissingReports(t *testing.T) {
	var m tokenMeter
	m.begin()
	if n := m.read(TurnTokens{Total: 30}); n.Total != 30 || n.Split {
		t.Fatal(n)
	}
	if n := m.read(TurnTokens{Total: 80}); n.Total != 80 {
		t.Fatal("added snapshots", n)
	}
	m.begin()
	if n := m.read(TurnTokens{Total: 100, Input: 80, Output: 20, Split: true}); n.Total != 20 || n.Split {
		t.Fatal("unknown split at baseline", n)
	}
	m.begin()
	m.begin()
	if n := m.read(TurnTokens{Total: 150}); n.Total != 0 {
		t.Fatal("counted an ambiguous delta after missing data", n)
	}
	m.begin()
	if n := m.read(TurnTokens{Total: 5}); n.Total != 0 {
		t.Fatal("counter reset", n)
	}
	m.begin()
	if n := m.read(TurnTokens{Total: 15}); n.Total != 10 {
		t.Fatal(n)
	}
}

func TestRecordedAgentTokens(t *testing.T) {
	var e Event
	sink := func(next Event) { e = next }
	c := &codexSession{thread: "thread", turn: &codexTurn{id: "turn"}}
	c.setSink(sink)
	c.meter.begin()
	c.handle(wire{Method: "thread/tokenUsage/updated", Params: json.RawMessage(`{"threadId":"thread","turnId":"turn","tokenUsage":{"last":{"totalTokens":10},"total":{"inputTokens":70,"outputTokens":30,"totalTokens":100}}}`)})
	c.meter.begin()
	c.handle(wire{Method: "thread/tokenUsage/updated", Params: json.RawMessage(`{"threadId":"thread","turnId":"turn","tokenUsage":{"last":{"totalTokens":7},"total":{"inputTokens":78,"outputTokens":41,"totalTokens":119}}}`)})
	if e.Recorded != (TurnTokens{Total: 19, Input: 8, Output: 11, Split: true}) || e.Usage.Total != 119 || e.Usage.ContextUsed != 7 {
		t.Fatal(e)
	}
	claude := &claudeSession{}
	claude.setSink(sink)
	claude.handle(wire{Method: "usage", Params: json.RawMessage(`{"contextUsed":100,"recorded":{"total":118,"input":88,"output":30,"split":true}}`)})
	if e.Recorded.Total != 118 || e.Recorded.Input != 88 || e.Recorded.Output != 30 || !e.Recorded.Split || e.Usage.ContextUsed != 100 {
		t.Fatal(e)
	}
	agy := &agySession{usage: Usage{Total: 9}}
	agy.setSink(sink)
	if err := agy.finish(wire{Result: json.RawMessage(`{"stopReason":"end_turn","usage":{"totalTokens":7}}`)}); err != nil {
		t.Fatal(err)
	}
	if e.Recorded.Total != 7 || e.Recorded.Split || e.Usage.Total != 16 {
		t.Fatal(e)
	}
	oc := &ocTurn{s: &ocSession{}, sink: sink}
	var event ocEvent
	if err := json.Unmarshal([]byte(`{"type":"session.step.ended","id":"first","data":{"assistantMessageID":"reply","tokens":{"input":8,"output":1,"reasoning":2,"cache":{"read":4,"write":1}}}}`), &event); err != nil {
		t.Fatal(err)
	}
	oc.handle(event)
	oc.handle(event)
	event.ID = "second"
	oc.handle(event)
	if e.Recorded != (TurnTokens{Total: 32, Input: 26, Output: 6, Split: true}) {
		t.Fatal(e)
	}
	event.Type = "session.usage.updated"
	oc.handle(event)
	if e.Recorded.Total != 0 {
		t.Fatal("double-counted session snapshot", e)
	}
}
