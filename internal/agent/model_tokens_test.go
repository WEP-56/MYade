package agent

import (
	"encoding/json"
	"testing"
)

func TestClaudeModelCountersCoverSteersAndAuxiliaryCalls(t *testing.T) {
	c := &claudeSession{}
	var got Event
	c.setSink(func(e Event) { got = e })
	run := func(fixture string) {
		c.handle(wire{Method: "usage", Params: json.RawMessage(fixture)})
	}
	run(`{"promptId":"one","recorded":{"total":95},"modelUsage":{"main":{"input":80,"output":20}}}`)
	if got.Recorded.Total != 100 || got.ByModel["main"].Total != 100 {
		t.Fatal(got)
	}
	run(`{"promptId":"two","recorded":{"total":25},"modelUsage":{"main":{"input":100,"output":25},"helper":{"input":7,"output":3}}}`)
	first := got.ByModel
	if got.Recorded.Total != 35 || first["main"].Total != 25 || first["helper"].Total != 10 {
		t.Fatal(got)
	}
	run(`{"promptId":"two","recorded":{"total":40},"modelUsage":{"main":{"input":110,"output":30},"helper":{"input":7,"output":3}}}`)
	if got.Recorded.Total != 50 || got.ByModel["main"].Total != 40 || first["main"].Total != 25 {
		t.Fatal(got)
	}
	run(`{"promptId":"three","recorded":{"total":12}}`)
	if got.Recorded.Total != 12 || len(got.ByModel) > 0 {
		t.Fatal(got)
	}
	run(`{"promptId":"four","recorded":{"total":3},"modelUsage":{"main":{"input":125,"output":30},"helper":{"input":7,"output":3}}}`)
	if got.Recorded.Total != 3 || len(got.ByModel) > 0 {
		t.Fatal(got)
	}
}

func TestCodexMeterStaleSampleAndLateReroute(t *testing.T) {
	s := &codexSession{thread: "t", turn: &codexTurn{id: "one", model: "first"}}
	var got Event
	s.setSink(func(e Event) { got = e })
	s.meter.begin()
	read := func(body string) { s.handle(wire{Method: "thread/tokenUsage/updated", Params: json.RawMessage(body)}) }
	read(`{"threadId":"t","tokenUsage":{"total":{"totalTokens":100}}}`)
	s.meter.begin()
	read(`{"threadId":"t","tokenUsage":{"total":{"totalTokens":150}}}`)
	if got.ByModel["first"].Total != 50 {
		t.Fatal(got)
	}
	read(`{"threadId":"t","tokenUsage":{"total":{"totalTokens":100}}}`)
	s.meter.begin()
	s.turn = &codexTurn{id: "two", model: "second"}
	read(`{"threadId":"t","tokenUsage":{"total":{"totalTokens":180}}}`)
	if got.ByModel["second"].Total != 30 {
		t.Fatal(got)
	}
	s.handle(wire{Method: "model/rerouted", Params: json.RawMessage(`{"threadId":"t","turnId":"two","toModel":"other"}`)})
	if got.Recorded.Total != 30 || got.ByModel[""].Total != 30 {
		t.Fatal(got)
	}
	s.meter = tokenMeter{}
	s.meter.begin()
	read(`{"threadId":"t","tokenUsage":{"total":{"inputTokens":210,"cachedInputTokens":140,"outputTokens":40,"reasoningOutputTokens":20,"totalTokens":250}}}`)
	if got.Recorded != (TurnTokens{Total: 250, Input: 210, Output: 40, Split: true}) {
		t.Fatal(got)
	}
}

func TestPiStreamMeasuresBeforeAbort(t *testing.T) {
	s := &piSession{}
	var reports []Event
	s.setSink(func(e Event) {
		if e.Recorded.Total > 0 {
			reports = append(reports, e)
		}
	})
	turn := piTurn{s: s}
	msg := json.RawMessage(`{"role":"assistant","provider":"provider","model":"first","usage":{"input":100,"output":83,"cacheRead":6000,"totalTokens":6183}}`)
	turn.handle(piEvent{Type: "message_end", Message: msg})
	turn.handle(piEvent{Type: "turn_end", Message: msg})
	turn.handle(piEvent{Type: "message_end", Message: json.RawMessage(`{"role":"assistant","provider":"provider","model":"second","usage":{"input":2,"output":1,"cacheWrite":7,"totalTokens":10}}`)})
	turn.handle(piEvent{Type: "agent_settled", Aborted: true})
	if !turn.aborted || len(reports) != 2 || reports[0].ByModel["provider/first"].Input != 6100 || reports[1].ByModel["provider/second"].Total != 10 || reports[1].Recorded.Total != 6193 || len(reports[0].ByModel) != 1 {
		t.Fatal(reports)
	}
}

func TestOpenCodeStepModelsAndAGYUnknown(t *testing.T) {
	var got Event
	sink := func(e Event) { got = e }
	o := ocTurn{s: &ocSession{}, sink: sink}
	for _, v := range []string{
		`{"type":"session.step.started","data":{"assistantMessageID":"a","model":{"providerID":"p","id":"one"}}}`,
		`{"type":"session.step.started","data":{"assistantMessageID":"b","model":{"providerID":"p","id":"two"}}}`,
		`{"type":"session.step.ended","id":"event-1","data":{"assistantMessageID":"a","tokens":{"input":7,"output":3}}}`,
		`{"type":"session.step.ended","id":"event-2","data":{"assistantMessageID":"b","tokens":{"input":9,"output":4}}}`,
		`{"type":"session.step.ended","id":"event-3","data":{"assistantMessageID":"c","tokens":{"input":3,"output":2}}}`,
	} {
		var ev ocEvent
		if err := json.Unmarshal([]byte(v), &ev); err != nil {
			t.Fatal(err)
		}
		o.handle(ev)
	}
	if got.Recorded.Total != 28 || got.ByModel["p/one"].Total != 10 || got.ByModel["p/two"].Total != 13 || got.ByModel[""].Total != 5 {
		t.Fatal(got)
	}
	a := &agySession{active: true, turnModel: "earlier"}
	a.setSink(sink)
	a.applyConfig([]agyOption{{Category: "model", CurrentValue: "later"}})
	if err := a.finish(wire{Result: json.RawMessage(`{"stopReason":"end_turn","usage":{"totalTokens":345}}`)}); err != nil {
		t.Fatal(err)
	}
	if got.ByModel[""].Total != 345 || got.Recorded.Split {
		t.Fatal(got)
	}
}
