package agent

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const providerTestPNG = "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII="

// Verify the exact ordering used by the timeline, not just the decoder.
func toolOutputs(t *testing.T, events []Event, call string) []*Media {
	t.Helper()
	var out []*Media
	completed := false
	for _, ev := range events {
		if strings.Contains(string(raw(ev)), providerTestPNG) {
			t.Fatal("binary payload leaked into event text or metadata")
		}
		if ev.Activity != nil && ev.Activity.ID == call && ev.Activity.Status == "completed" {
			completed = true
		}
		if ev.Media != nil {
			if !completed || ev.Activity != nil || ev.Text != "" {
				t.Fatal("expected separate media after tool completion")
			}
			out = append(out, ev.Media)
		}
	}
	if len(out) == 0 || out[0].Kind != "image" || out[0].MIME != "image/png" || out[0].ID == "" ||
		base64.StdEncoding.EncodeToString(out[0].Data) != providerTestPNG {
		t.Fatal("missing tool image or wrong bytes")
	}
	return out
}

func TestPiToolMedia(t *testing.T) {
	s := &piSession{}
	var events []Event
	s.setSink(func(e Event) { events = append(events, e) })
	turn := piTurn{s: s, promptID: "1"}
	image := `{"type":"image","mimeType":"image/png","data":"` + providerTestPNG + `"}`
	result := `{"type":"tool_execution_end","toolCallId":"a","toolName":"read","isError":false,"result":{"content":[{"type":"text","text":"thumbnail"},{"type":"extension","data":{"ui":true}},` + image + `],"structuredContent":[` + image + `]}}`
	for _, line := range []string{
		`{"type":"tool_execution_update","toolCallId":"partial","partialResult":{"content":[` + image + `]}}`,
		`{"type":"tool_execution_end","toolCallId":"error","isError":true,"result":{"content":[` + image + `]}}`,
		result, result,
		`{"type":"message_end","message":{"role":"toolResult","content":[` + image + `]}}`,
		`{"type":"agent_end","messages":[{"role":"toolResult","content":[` + image + `]}]}`,
	} {
		var event piEvent
		if err := json.Unmarshal([]byte(line), &event); err != nil {
			t.Fatal(err)
		}
		turn.handle(event)
	}
	if out := toolOutputs(t, events, "a"); len(out) != 1 || events[2].Activity.Output != "thumbnail" {
		t.Fatal("unexpected Pi activity, duplicate or non-final image")
	}
}

func TestOpenCodeToolMedia(t *testing.T) {
	var events []Event
	turn := ocTurn{s: &ocSession{}, sink: func(e Event) { events = append(events, e) }}
	// @opencode/client 2.5.1 SessionToolSuccess.data.content: text or MIME
	// tagged files. This tests transport; the store inspects file signatures.
	const video = "AAAAIGZ0eXBpc29t"
	frame := `data: {"type":"session.tool.success","data":{"sessionID":"s","assistantMessageID":"m","id":"a","executed":false,"content":[{"type":"text","text":"thumbnail"},{"type":"file","mime":"image/png","uri":"data:image/png;base64,` + providerTestPNG + `"},{"type":"file","mime":"video/mp4","uri":"data:video/mp4;base64,` + video + `"},{"type":"file","mime":"image/png","uri":"file:///tmp/p.png"},{"type":"file","mime":"image/png","uri":"https://example.invalid/p.png"},{"type":"file","mime":"image/png","uri":"data:video/mp4;base64,` + video + `"}]}}` + "\n\n"
	stream := strings.Replace(frame, `"sessionID":"s"`, `"sessionID":"other"`, 1) +
		strings.Replace(frame, "tool.success", "tool.failed", 1) + frame + frame
	frames := make(chan ocFrame, 8)
	readOCStream(t.Context(), "s", io.NopCloser(strings.NewReader(stream)), frames)
	for f := range frames {
		if f.err != nil {
			t.Fatal(f.err)
		}
		if done, err := turn.handle(f.event); done || err != nil {
			t.Fatalf("unexpected terminal status: %v", err)
		}
	}
	out := toolOutputs(t, events, "a")
	if len(out) != 3 || out[1].Kind != "video" || base64.StdEncoding.EncodeToString(out[1].Data) != video ||
		out[1].ID == out[0].ID || out[2].Error == "" || len(out[2].Data) != 0 || events[1].Activity.Output != "thumbnail" {
		t.Fatal("unexpected OpenCode inline files, mismatch handling or activity")
	}
}

func TestClaudeToolMediaBridge(t *testing.T) {
	if _, err := claudeNode(); err != nil {
		t.Skip(err)
	}
	t.Setenv("MYADE_TEST_PROVIDER", Claude)
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(t.TempDir(), "项目 空间")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	s, err := openClaude(ctx, Config{Executable: exe, Cwd: dir, MCP: []MCPServer{{Name: "example-readonly", Command: exe}}}, false)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	for range 2 {
		var events []Event
		if err := s.Prompt(ctx, "media-fixture", func(e Event) { events = append(events, e) }); err != nil {
			t.Fatal(err)
		}
		if out := toolOutputs(t, events, "tool1"); len(out) != 1 {
			t.Fatal("expected one Claude image per turn")
		}
	}
}
