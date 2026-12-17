package app

import (
	"encoding/json"
	"strings"
	"testing"

	"myade/internal/data"
)

func TestToolDetailProjectionBoundary(t *testing.T) {
	work := data.TimelineEntry{Kind: data.EntryActivity, Activity: data.ActivityCommand, ActivityStatus: "failed", Title: "go test ./...", ToolInput: "go test ./...", ToolOutput: "not persisted", DurationMS: 2300}
	entries := []data.TimelineEntry{{Kind: data.EntryActivity, Activity: data.ActivityThought}, work}
	if activitySummary(entries) != "运行命令" || workCount(entries) != 1 {
		t.Fatal(activitySummary(entries))
	}
	if workStatus(work) != "未完成 · 2.3 秒" || workInput(work) != "go test ./..." {
		t.Fatal(workStatus(work))
	}
	b, err := json.Marshal(work)
	if err != nil || strings.Contains(string(b), "not persisted") || strings.Contains(string(b), "ToolInput") {
		t.Fatalf("tool preview serialized: %s (%v)", b, err)
	}
}
