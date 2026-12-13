package app

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"myade/internal/extensions"
)

func extensionTestUI(t *testing.T) liveTestUI {
	t.Helper()
	home := t.TempDir()
	for _, key := range []string{"HOME", "USERPROFILE"} {
		t.Setenv(key, home)
	}
	for _, key := range []string{"APPDATA", "XDG_CONFIG_HOME"} {
		t.Setenv(key, filepath.Join(home, ".config"))
	}
	for _, key := range []string{"CODEX_HOME", "CLAUDE_CONFIG_DIR", "PI_CODING_AGENT_DIR", "OPENCODE_CONFIG_DIR", "OPENCODE_CONFIG"} {
		t.Setenv(key, "")
	}
	v := newLiveTestUI(t, t.TempDir())
	t.Cleanup(v.Close)
	return v
}

func extensionWait(t *testing.T, v liveTestUI, text string) {
	t.Helper()
	deadline := time.Now().Add(4 * time.Second)
	for !v.HasText(text) || v.HasText("正在读取或同步配置…") {
		if time.Now().After(deadline) {
			t.Fatalf("waiting for %q: %q", text, v.Texts())
		}
		runtime.Gosched()
		v.Frame()
	}
}

func TestExtensionPages(t *testing.T) {
	v := extensionTestUI(t)
	v.Resize(960, 760)
	v.app.draft.Set("保留草稿")
	v.Frame()
	v.click(t, "用量统计")
	v.click(t, "MCP")
	extensionWait(t, v, "subagent")
	v.visible(t, "设计画布", true)
	v.visible(t, "本机记录", false)
	v.click(t, "添加 MCP 服务")
	if err := v.Focus("MCP 配置正文"); err != nil {
		t.Fatal(err)
	}
	v.Type(`{"name":"local-fixture","command":"not-executed","env":{"KEY":"test-secret"}}`)
	v.Frame()
	v.click(t, "预览配置")
	v.click(t, "Codex")
	v.click(t, "仅当前项目")
	v.capture(t, "mcp-review")
	if _, err := os.Stat(extensions.MCPPath(v.root)); !os.IsNotExist(err) {
		t.Fatal("preview must not write")
	}
	v.click(t, "确认保存")
	extensionWait(t, v, "local-fixture")
	if strings.Contains(strings.Join(v.Texts(), ""), "test-secret") {
		t.Fatal("exposed secret in list")
	}
	servers, err := extensions.ActiveMCP(v.root, v.root, "codex")
	if err != nil || len(servers) != 1 || servers[0].Name != "local-fixture" || servers[0].Env["KEY"] != "test-secret" {
		t.Fatalf("saved wrong config: %v (%d)", err, len(servers))
	}
	if other, err := extensions.ActiveMCP(v.root, t.TempDir(), "codex"); err != nil || len(other) != 0 {
		t.Fatal("project scope leaked")
	}
	v.capture(t, "mcp-page")
	if err := v.Focus("搜索本机 MCP"); err != nil {
		t.Fatal(err)
	}
	v.Type("nomatch")
	v.Frame()
	v.visible(t, "local-fixture", false)
	v.Key(ui.Ctrl, ui.KeyN)
	v.Frame()
	if v.app.extensionTab.Peek() != "" {
		t.Fatal("new draft did not return to chat")
	}
	v.app.draft.Set("保留草稿")
	v.Frame()
	v.click(t, "Skills")
	extensionWait(t, v, "导入技能")
	v.click(t, "导入技能")
	source := filepath.Join(t.TempDir(), "fixture-notes")
	if err := os.MkdirAll(source, 0700); err != nil {
		t.Fatal(err)
	}
	const skill = "---\nname: fixture-notes\ndescription: 收集笔记\n---\nDo not execute."
	if err := os.WriteFile(filepath.Join(source, "SKILL.md"), []byte(skill), 0600); err != nil {
		t.Fatal(err)
	}
	if err := v.Focus("技能来源"); err != nil {
		t.Fatal(err)
	}
	v.Type(source)
	v.Frame()
	v.click(t, "确认导入")
	extensionWait(t, v, "fixture-notes")
	v.click(t, "同步技能：fixture-notes")
	v.click(t, "仅当前项目")
	v.click(t, "Codex")
	v.capture(t, "skills-sync")
	target := filepath.Join(v.root, ".agents", "skills", "fixture-notes", "SKILL.md")
	if _, err := os.Stat(target); !os.IsNotExist(err) {
		t.Fatal("sync preview wrote to project")
	}
	v.click(t, "确认同步")
	extensionWait(t, v, "已同步 fixture-notes，请在目标 Agent 的新会话中使用")
	if !v.Checked("fixture-notes · Codex") {
		t.Fatal("synced skill not shown in Codex column")
	}
	if content, err := os.ReadFile(target); err != nil || string(content) != skill {
		t.Fatal("sync did not deliver the selected manifest", err)
	}
	v.capture(t, "skills-page")
	v.click(t, "返回对话")
	if v.app.extensionTab.Peek() != "" || v.app.draft.Peek() != "保留草稿" || len(v.host.starts) > 0 {
		t.Fatal("extension pages changed chat")
	}
	if len(v.Untracked()) > 0 || len(v.StaticEffects()) > 0 {
		t.Error(v.Untracked(), v.StaticEffects())
	}
}

func TestExtensionNativeReview(t *testing.T) {
	v := extensionTestUI(t)
	config := filepath.Join(v.root, ".mcp.json")
	const raw = `{"mcpServers":{"sample":{"command":"node","args":["service.js"],"env":{"TOKEN":"private-value"}}}}`
	if err := os.WriteFile(config, []byte(raw), 0600); err != nil {
		t.Fatal(err)
	}
	v.click(t, "MCP")
	extensionWait(t, v, "sample")
	v.click(t, "导入 MCP：sample")
	if strings.Contains(strings.Join(v.Texts(), ""), "private-value") {
		t.Fatal("private field rendered on opening review")
	}
	v.click(t, "取消配置")
	if _, err := os.Stat(extensions.MCPPath(v.root)); !os.IsNotExist(err) {
		t.Fatal("cancelled import mutated store")
	}
	v.click(t, "导入 MCP：sample")
	v.click(t, "Codex")
	v.click(t, "确认保存")
	extensionWait(t, v, "项目 · 含原生")
	items, err := extensions.ActiveMCP(v.root, v.root, "codex")
	if err != nil || len(items) != 1 || items[0].Env["TOKEN"] != "private-value" {
		t.Fatal("native payload lost")
	}
	v.click(t, "配置 MCP：sample")
	v.click(t, "Codex")
	v.click(t, "确认保存")
	extensionWait(t, v, "项目 · 仅原生")
	if items, err := extensions.ActiveMCP(v.root, v.root, "codex"); err != nil || len(items) != 0 {
		t.Fatal("disabled MCP remains active")
	}
	v.click(t, "移除 MCP：sample")
	v.click(t, "确认移除")
	extensionWait(t, v, "已移除 sample")
	v.visible(t, "原生 · 项目", true)
	v.visible(t, "配置 MCP：sample", false)
	if b, err := os.ReadFile(config); err != nil || string(b) != raw {
		t.Fatal("native config changed")
	}
}

func TestExtensionReviewKeepsFailedDraft(t *testing.T) {
	v := extensionTestUI(t)
	if err := os.WriteFile(filepath.Join(v.root, ".mcp.json"), []byte(`{"mcpServers":{"duplicate":{"command":"node"}}}`), 0600); err != nil {
		t.Fatal(err)
	}
	v.click(t, "MCP")
	extensionWait(t, v, "duplicate")
	v.click(t, "添加 MCP 服务")
	if err := v.Focus("MCP 配置正文"); err != nil {
		t.Fatal(err)
	}
	v.Type(`{"name":"duplicate","type":"http","url":"https://example.org/redacted-path?token=hidden-query"}`)
	v.Frame()
	v.click(t, "预览配置")
	if info := strings.Join(v.Texts(), " "); strings.Contains(info, "hidden-query") || strings.Contains(info, "redacted-path") {
		t.Fatal("URL details leaked in preview")
	}
	v.click(t, "仅当前项目")
	v.click(t, "Claude")
	v.click(t, "确认保存")
	extensionWait(t, v, "claude-code 已存在原生 MCP「duplicate」，请换名或取消该目标")
	v.visible(t, "确认保存", true)
	v.click(t, "Claude")
	v.click(t, "Codex")
	v.click(t, "确认保存")
	extensionWait(t, v, "已保存 1 项配置 · 下次建立连接时应用")
	servers, err := extensions.ActiveMCP(v.root, v.root, "codex")
	if err != nil || len(servers) != 1 || !strings.Contains(servers[0].URL, "hidden-query") {
		t.Fatal("retry lost URL details", err)
	}
}
