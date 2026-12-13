package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"myade/internal/extensions"
)

func TestMCPMatrixReviewedRouting(t *testing.T) {
	v := extensionTestUI(t)
	v.Resize(960, 760)
	config := filepath.Join(v.root, ".mcp.json")
	const raw = `{"mcpServers":{"sample":{"command":"node","args":["private-arg"],"env":{"KEY":"private-value"}}}}`
	if err := os.WriteFile(config, []byte(raw), 0600); err != nil {
		t.Fatal(err)
	}
	v.click(t, "MCP")
	extensionWait(t, v, "sample")
	check := func(agent string, checked, locked bool) {
		t.Helper()
		info, ok := v.AccessByRole(ui.RoleCheckBox, "sample · "+agent)
		if !ok || info.Checked != checked || info.Disabled != locked {
			t.Fatalf("unexpected %s checkbox: exists %v, checked %v, disabled %v", agent, ok, info.Checked, info.Disabled)
		}
	}
	check("Claude Code", true, true)
	check("Codex", false, false)
	v.click(t, "sample · Codex")
	if strings.Contains(strings.Join(v.Texts(), ""), "private-") {
		t.Fatal("review exposed hidden command arguments or credentials")
	}
	v.click(t, "取消配置")
	check("Codex", false, false)
	if _, err := os.Stat(extensions.MCPPath(v.root)); !os.IsNotExist(err) {
		t.Fatal("preview wrote a file")
	}
	toggle := func(agent string) {
		t.Helper()
		v.click(t, "sample · "+agent)
		v.click(t, "确认保存")
		extensionWait(t, v, "已保存 1 项配置")
	}
	toggle("Codex")
	check("Claude Code", true, true)
	check("Codex", true, false)
	v.capture(t, "mcp-matrix-mixed")
	toggle("Pi")
	check("Pi", true, false)
	check("Codex", true, false)
	toggle("Codex")
	check("Pi", true, false)
	check("Codex", false, false)
	check("Claude Code", true, true)
	entries, err := extensions.ActiveMCP(v.root, v.root, "pi")
	if err != nil || len(entries) != 1 || entries[0].Env["KEY"] != "private-value" || len(entries[0].Args) != 1 || entries[0].Args[0] != "private-arg" {
		t.Fatal("toggle lost managed targets or hidden parameters", err)
	}
	if native, err := os.ReadFile(config); err != nil || string(native) != raw || len(v.host.starts) > 0 {
		t.Fatal("matrix changed native configuration or started a session", err)
	}
}

func TestMCPMatrixDistinctDefinitions(t *testing.T) {
	v := extensionTestUI(t)
	config := filepath.Join(v.root, ".mcp.json")
	const raw = `{"mcpServers":{"sample":{"type":"http","url":"https://example.org/other-secret"}}}`
	if err := os.WriteFile(config, []byte(raw), 0600); err != nil {
		t.Fatal(err)
	}
	if err := extensions.SaveMCP(v.root, extensions.MCPEntry{Name: "sample", Type: "http", URL: "https://example.org/secret", Project: v.root, Agents: []string{"codex"}}); err != nil {
		t.Fatal(err)
	}
	entries, warnings := extensions.ListMCP(v.root, v.root)
	if len(entries) != 2 || len(warnings) != 0 {
		t.Fatal("missing isolated test fixtures")
	}
	l := extensionLibrary{mcp: entries}
	rows := l.mcpMatrixRows("sample", "")
	if len(rows) != 2 || rows[0].Cells["claude-code"].Click != nil || rows[1].Cells["pi"].Click != nil || rows[0].Cells["pi"].Click == nil {
		t.Fatal("different hidden URLs should not merge or overwrite one another")
	}
	if len(l.mcpMatrixRows("secret", "")) > 0 || len(l.mcpMatrixRows("sample", "claude-code")) != 1 {
		t.Fatal("filter exposed secrets or dropped native membership")
	}
	l.mcp = []extensions.MCPEntry{{Name: "stream", Type: "sse", URL: "https://example.org"}}
	row := l.mcpMatrixRows("", "")[0]
	if row.Cells["codex"].Click != nil || row.Cells["antigravity"].Click == nil {
		t.Fatal("MCP transport support not reflected in checkbox state")
	}
}
