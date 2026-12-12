package agent

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestPiRetryAndTools(t *testing.T) {
	var text, status string
	var tools []Activity
	s := &piSession{}
	s.setSink(func(e Event) {
		text += e.Text
		if e.Status != "" {
			status = e.Status
		}
		if e.Activity != nil {
			tools = append(tools, *e.Activity)
		}
	})
	turn := piTurn{s: s}
	feed := func(line string) {
		t.Helper()
		var e piEvent
		if err := json.Unmarshal([]byte(line), &e); err != nil {
			t.Fatal(err)
		}
		turn.handle(e)
	}
	feed(`{"type":"agent_end","messages":[{"role":"assistant","stopReason":"error","errorMessage":"429 busy"}],"willRetry":true}`)
	feed(`{"type":"auto_retry_start","attempt":1,"maxAttempts":3,"delayMs":2000,"errorMessage":"429 token=private"}`)
	if turn.settled || !strings.Contains(status, "429") || strings.Contains(status, "private") {
		t.Fatalf("premature end or unsafe diagnostic %q", status)
	}
	feed(`{"type":"auto_retry_end","success":true}`)
	feed(`{"type":"tool_execution_start","toolCallId":"a","toolName":"read","args":{"path":"main.go"}}`)
	feed(`{"type":"tool_execution_update","toolCallId":"a","toolName":"read","partialResult":{"content":[{"type":"text","text":"partial"}]}}`)
	feed(`{"type":"tool_execution_end","toolCallId":"a","toolName":"read","isError":true,"result":{"content":[{"type":"text","text":"missing"}]}}`)
	feed(`{"type":"message_update","assistantMessageEvent":{"type":"text_delta","delta":"hel"}}`)
	feed(`{"type":"message_update","assistantMessageEvent":{"type":"text_end","content":"hello"}}`)
	feed(`{"type":"message_end","message":{"role":"assistant","content":[{"type":"text","text":"hello"}],"stopReason":"stop"}}`)
	feed(`{"type":"agent_settled","aborted":false}`)
	if !turn.settled || turn.failure != "" || text != "hello" {
		t.Fatalf("final output %q error %q", text, turn.failure)
	}
	if len(tools) != 3 || tools[0].Kind != "read" || tools[1].Detail != "partial" || tools[2].ID != "a" || tools[2].Status != "failed" || tools[2].Detail != "missing" {
		t.Fatalf("tool updates %+v", tools)
	}
}
