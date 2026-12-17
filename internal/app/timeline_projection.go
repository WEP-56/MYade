package app

import (
	"fmt"
	"strings"

	"myade/internal/data"
)

// Port of Paseo's tool-calls/detail-level overview projection: consecutive
// activities share the first item's ID; all other entries break the run.
type timelineRow struct {
	id      string
	entries []data.TimelineEntry
}

func timelineRows(entries []data.TimelineEntry) []timelineRow {
	rows := make([]timelineRow, 0, len(entries))
	for i := 0; i < len(entries); {
		end := i + 1
		if isWork(entries[i]) {
			for end < len(entries) && isWork(entries[end]) {
				end++
			}
		}
		rows = append(rows, timelineRow{entries[i].ID, entries[i:end]})
		i = end
	}
	return rows
}

func workCount(entries []data.TimelineEntry) int {
	n := 0
	for _, e := range entries {
		if e.Activity != data.ActivityThought {
			n++
		}
	}
	if n == 0 {
		return len(entries)
	}
	return n
}

func activitySummary(entries []data.TimelineEntry) string {
	counts := make(map[data.ActivityKind]int)
	var kinds []data.ActivityKind
	hasTools := false
	for _, e := range entries {
		if e.Activity != data.ActivityThought {
			hasTools = true
			break
		}
	}
	for _, entry := range entries {
		if hasTools && entry.Activity == data.ActivityThought {
			continue
		}
		kind := entry.Activity
		// Older turns stored both operations as "image" with distinct titles.
		if kind == data.ActivityImage && entry.Title == "生成图片" {
			kind = data.ActivityImageGen
		}
		if activityName(kind) == "" {
			kind = ""
		}
		if counts[kind] == 0 {
			kinds = append(kinds, kind)
		}
		counts[kind]++
	}
	labels := make([]string, 0, len(kinds))
	for _, kind := range kinds {
		name := activityName(kind)
		if name == "" {
			name = "工具操作"
		}
		if count := counts[kind]; count > 1 {
			name = fmt.Sprintf("%s %d 次", name, count)
		}
		labels = append(labels, name)
	}
	return strings.Join(labels, " · ")
}

func activityName(kind data.ActivityKind) string {
	switch kind {
	case data.ActivityRead:
		return "读取文件"
	case data.ActivityCommand:
		return "运行命令"
	case data.ActivitySearch:
		return "搜索"
	case data.ActivityEdit:
		return "编辑文件"
	case data.ActivityImage:
		return "查看图片"
	case data.ActivityImageGen:
		return "生成图片"
	case data.ActivityThought:
		return "思考"
	case data.ActivityPlan:
		return "执行计划"
	default:
		return ""
	}
}
