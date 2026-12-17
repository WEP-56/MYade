package agent

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestToolPreviewProjection(t *testing.T) {
	if got := toolArgumentPreview(json.RawMessage(`{"command":"go test ./...","authorization":"token","unrecognized":"irrelevant"}`)); got != "command: go test ./..." {
		t.Fatal(got)
	}
	raw := codexOutput{Result: json.RawMessage(`{"content":[{"type":"text","text":"Build passed"},{"type":"image","data":"binary"},{"type":"text","text":"password=unseen"}]}`)}
	if got := raw.toolText("mcpToolCall"); got != "Build passed\n［敏感内容已隐藏］" {
		t.Fatal(got)
	}
	got := ToolPreview(strings.Repeat("测试 ", 700) + "do not show")
	if !strings.HasSuffix(got, "［预览已截断］") || strings.Contains(got, "do not show") {
		t.Fatal(got)
	}
}
