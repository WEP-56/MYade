package agent

import (
	"encoding/json"
	"strings"
	"testing"
)

// ACP v1 ContentBlock fixtures, as in Kettu's acp/mapper.test.ts. These
// exercise the adapter, not any particular agy model or CLI capability.
func TestAgyACPToolMedia(t *testing.T) {
	s := &agySession{id: "active", active: true}
	var events []Event
	emit := func(e Event) { events = append(events, e) }
	s.setSink(emit)
	s.outputs = &agyOutputs{emit: emit}
	update := func(session, body string) {
		s.handle(wire{Method: "session/update", Params: json.RawMessage(`{"sessionId":"` + session + `","update":` + body + `}`)})
	}
	image := `{"type":"image","mimeType":"image/png","data":"` + providerTestPNG + `"}`
	message := `{"sessionUpdate":"agent_message_chunk","messageId":"answer","content":` + image + `}`
	tool := `{"sessionUpdate":"tool_call_update","toolCallId":"t","status":"completed","content":[{"type":"content","content":{"type":"text","text":"thumbnail"}},{"type":"content","content":` + image + `}]}`
	update("foreign", message)
	update("active", strings.Replace(message, "agent_message_chunk", "user_message_chunk", 1))
	update("active", strings.Replace(message, "agent_message_chunk", "agent_thought_chunk", 1))
	update("active", strings.Replace(tool, "completed", "failed", 1))
	update("active", strings.Replace(tool, "completed", "in_progress", 1))
	update("active", tool)
	update("active", tool)
	if out := toolOutputs(t, events, "tool:t"); len(out) != 1 || events[len(events)-1].Activity.Detail != "thumbnail" {
		t.Fatal("expected one completed ACP tool image")
	}
	events = nil
	update("active", message)
	update("active", message)
	update("active", `{"sessionUpdate":"agent_message_chunk","messageId":"answer","content":{"type":"resource","resource":{"uri":"file:///ignored","mimeType":"video/mp4","blob":"AAAAIGZ0eXBpc29t"}}}`)
	update("active", `{"sessionUpdate":"agent_message_chunk","content":{"type":"resource_link","uri":"https://example.invalid/test.png","mimeType":"image/png"}}`)
	update("active", `{"sessionUpdate":"agent_message_chunk","content":{"type":"resource","resource":{"uri":"file:///ignored","mimeType":"video/mp4","text":"not bytes"}}}`)
	s.stopRequests()
	update("active", strings.Replace(message, "answer", "late", 1))
	if len(events) != 2 || events[0].Media.Kind != "image" || events[1].Media.Kind != "video" ||
		events[1].Media.Path != "" || events[1].Media.Error != "" || events[1].Media.ID == events[0].Media.ID {
		t.Fatal("expected only inline ACP image and typed resource bytes")
	}
}
