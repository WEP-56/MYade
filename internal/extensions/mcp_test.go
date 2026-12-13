package extensions

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

func mcpFixture(t *testing.T) (home, dir, project string) {
	t.Helper()
	home, dir, project = t.TempDir(), t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	for _, v := range []string{"CODEX_HOME", "CLAUDE_CONFIG_DIR", "PI_CODING_AGENT_DIR", "XDG_CONFIG_HOME", "OPENCODE_CONFIG_DIR", "OPENCODE_CONFIG"} {
		t.Setenv(v, "")
	}
	return
}

func mcpFixtureWrite(t *testing.T, root, rel, text string) string {
	t.Helper()
	path := filepath.Join(root, rel)
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestMCPNativeDiscoveryDoesNotModifyFilesOrExposeSecrets(t *testing.T) {
	home, dir, cwd := mcpFixture(t)
	const sample = "SAMPLE_DO_NOT_REVEAL"
	encoded, _ := json.Marshal(cwd)
	files := map[string]string{
		".codex/config.toml":              "[mcp_servers.docs]\nurl='https://example.invalid/SAMPLE_DO_NOT_REVEAL'\nbearer_token_env_var='MYADE_FIXTURE'\n[mcp_servers.docs.http_headers]\nAccept='application/json'\n",
		".gemini/config/mcp_config.json":  `{"mcpServers":{"agy-demo":{"serverUrl":"https://example.invalid/agy","headers":{"X-Key":"SAMPLE_DO_NOT_REVEAL"}}}}`,
		".pi/agent/mcp.json":              `{"mcpServers":{"pi-demo":{"command":"fixture","env":{"SAMPLE":"SAMPLE_DO_NOT_REVEAL"}}}}`,
		".claude.json":                    `{"projects":{` + string(encoded) + `:{"mcpServers":{"local":{"command":"fixture"}}},"unrelated":{"mcpServers":{"foreign":{"command":"fixture"}}}},"mcpServers":{"claude-demo":{"type":"sse","url":"https://example.invalid/sse?key=SAMPLE_DO_NOT_REVEAL"}}}`,
		".config/opencode/opencode.jsonc": "{\n// test\n" + `"mcp":{"open-demo":{"type":"local","command":["fixture","SAMPLE_DO_NOT_REVEAL"],"environment":{"X":"SAMPLE_DO_NOT_REVEAL"}},},}`,
	}
	for k, v := range files {
		mcpFixtureWrite(t, home, k, v)
	}
	mcpFixtureWrite(t, cwd, ".mcp.json", `{"mcpServers":{"project":{"command":"fixture"}}}`)
	entries, warnings := ListMCP(dir, cwd)
	if len(warnings) > 0 || len(entries) != 7 {
		t.Fatalf("found=%d warnings=%v", len(entries), warnings)
	}
	var imported MCPEntry
	for _, e := range entries {
		if !e.Native || e.Source == "" || len(e.Agents) != 1 || e.Name == "foreign" {
			t.Fatal("bad native source")
		}
		if (e.Name == "local" || e.Name == "project") != (e.Project == cwd) {
			t.Fatal("wrong project")
		}
		view, _ := json.Marshal(e)
		if strings.Contains(string(view), sample) {
			t.Fatal("list exposed a hidden value")
		}
		full := MCPForEdit(e)
		switch e.Name {
		case "open-demo":
			if full.Command != "fixture" || !slices.Equal(full.Args, []string{sample}) || full.Env["X"] != sample {
				t.Fatal("lost OpenCode config")
			}
		case "docs":
			if full.Headers["Authorization"] != "Bearer ${MYADE_FIXTURE}" || full.Headers["Accept"] != "application/json" {
				t.Fatal("invalid Codex headers")
			}
			imported = e
		case "claude-demo":
			if full.Type != "sse" {
				t.Fatal("lost SSE type")
			}
		case "agy-demo":
			if full.Headers["X-Key"] != sample {
				t.Fatal("lost AGY headers")
			}
		}
	}
	if _, err := os.Stat(MCPPath(dir)); !os.IsNotExist(err) {
		t.Fatal("discovery wrote to disk")
	}
	if err := SaveMCP(dir, imported); err == nil {
		t.Fatal("native name should be reserved")
	}
	imported.Agents = []string{"pi"}
	if err := SaveMCP(dir, imported); err != nil {
		t.Fatal(err)
	}
	t.Setenv("MYADE_FIXTURE", "late-bound")
	active, err := ActiveMCP(dir, cwd, "pi")
	if err != nil || len(active) != 1 || active[0].Headers["Authorization"] != "Bearer late-bound" || !strings.HasSuffix(active[0].URL, sample) {
		t.Fatalf("bad native import: %v", err)
	}
	for path, original := range files {
		actual, err := os.ReadFile(filepath.Join(home, path))
		if err != nil || string(actual) != original {
			t.Fatalf("native file modified: %s", path)
		}
	}
	data, _ := os.ReadFile(MCPPath(dir))
	if strings.Contains(string(data), "late-bound") {
		t.Fatal("expanded credentials persisted")
	}
	if runtime.GOOS != "windows" {
		info, err := os.Stat(MCPPath(dir))
		if err != nil || info.Mode().Perm()&0077 != 0 {
			t.Fatal("managed definitions should be user-private")
		}
	}
}

func TestMCPScopedOverlayAndTargetEdit(t *testing.T) {
	_, dir, cwd := mcpFixture(t)
	other := t.TempDir()
	global := MCPEntry{Name: "demo", Command: "fixture", Args: []string{"--mode", "abc"}, Env: map[string]string{"VAR": "${MYADE_FIXTURE}"}, Agents: []string{"codex", "codex", "pi"}}
	local := MCPEntry{Name: "demo", Command: "./fixture", Project: cwd}
	if err := SaveMCPBatch(dir, []MCPEntry{global, local}); err != nil {
		t.Fatal(err)
	}
	t.Setenv("MYADE_FIXTURE", "first")
	check := func(project, id, command string) {
		t.Helper()
		got, err := ActiveMCP(dir, project, id)
		if err != nil {
			t.Fatal(err)
		}
		if command == "" {
			if len(got) != 0 {
				t.Fatal("unexpectedly active")
			}
			return
		}
		if len(got) != 1 || got[0].Command != command {
			t.Fatal("wrong command")
		}
	}
	check(cwd, "codex", "")
	check(other, "codex", "fixture")
	check(other, "claude-code", "")
	local.Agents = []string{"pi"}
	if err := SaveMCP(dir, local); err != nil {
		t.Fatal(err)
	}
	check(cwd, "pi", "./fixture")
	entries, warnings := ListMCP(dir, other)
	if len(entries) != 1 || len(warnings) != 0 || len(entries[0].Agents) != 2 {
		t.Fatal("wrong global list")
	}
	view := entries[0]
	view.Agents = []string{"claude-code"}
	if err := SaveMCP(dir, view); err != nil {
		t.Fatal(err)
	}
	t.Setenv("MYADE_FIXTURE", "second")
	check(other, "codex", "")
	got, err := ActiveMCP(dir, other, "claude-code")
	if err != nil || len(got) != 1 || !slices.Equal(got[0].Args, global.Args) || got[0].Env["VAR"] != "second" {
		t.Fatal("masked target edit lost arguments/env")
	}
	if err := DeleteMCP(dir, "DEMO", cwd); err != nil {
		t.Fatal(err)
	}
	check(cwd, "claude-code", "fixture")
	if err := DeleteMCP(dir, "demo", ""); err != nil {
		t.Fatal(err)
	}
	check(cwd, "claude-code", "")
}

func TestMCPRejectsUnsupportedAndAmbiguousConfigs(t *testing.T) {
	for _, input := range []string{
		`{"name":"myADE","command":"fixture"}`, `{"name":"demo","url":"https://user:SAMPLE@example.invalid"}`,
		`{"name":"demo","type":"stdio","command":"fixture","url":"https://example.invalid"}`,
		`{"name":"demo","command":"fixture","args":[false]}`, `{"name":"demo","command":"fixture","disabled":true}`,
		`{"name":"demo","command":"fixture","allowedTools":["restricted"]}`, `{"name":"xx","url":"file:///private"}`,
		`{"name":"demo","url":"https://example.invalid","headers":{"A":"SAMPLE\r\nX:y"}}`,
		`{"name":"demo","command":"fixture","agents":["codex"]}`, `{"mcpServers":{"ABC":{"command":"foo"},"abc":{"command":"bar"}}}`,
		`{"name":"demo","url":"https://example.invalid","headers":{"Authorization":"SAMPLE"},"bearer_token_env_var":"TOKEN"}`,
		`{"name":"demo","command":"fixture","enabled":"false"}`, `{"name":"demo","command":"fixture","cwd":"SAMPLE"}`,
		`{"mcp":{"remote":{"type":"remote","url":"https://example.invalid","oauth":{"clientId":"SAMPLE"}}}}`,
		`[mcp_servers.demo] invalid=SAMPLE`,
	} {
		if _, err := ParseMCP(input); err == nil || strings.Contains(err.Error(), "SAMPLE") {
			t.Fatal("invalid config accepted or leaked in an error")
		}
	}
	_, dir, cwd := mcpFixture(t)
	for _, cmd := range []string{"./fixture", `..\fixture.exe`, `C:fixture.exe`, `\\server\path\fixture.exe`} {
		if SaveMCP(dir, MCPEntry{Name: "demo", Command: cmd}) == nil {
			t.Fatal("global relative/network executable accepted")
		}
	}
	if err := SaveMCP(dir, MCPEntry{Name: "demo", Command: filepath.Join(cwd, "fixture")}); err != nil {
		t.Fatal(err)
	}
	if SupportsMCP("codex", "sse") || SupportsMCP("pi", "sse") || SupportsMCP("opencode", "sse") || !SupportsMCP("claude-code", "sse") || !SupportsMCP("antigravity", "sse") {
		t.Fatal("incorrect SSE capability matrix")
	}
}

func TestMCPNativeConflictAndFailureIsolation(t *testing.T) {
	home, dir, cwd := mcpFixture(t)
	t.Setenv("CODEX_HOME", filepath.Join(home, "override"))
	mcpFixtureWrite(t, home, "override/config.toml", "[mcp_servers.myade]\nenabled = false\n[mcp_servers.reserved]\ntransport='unsupported'\n")
	if CheckNativeMCP(cwd, "codex", "myade") == nil || CheckNativeMCP(cwd, "codex", "reserved") == nil {
		t.Fatal("must reserve unsupported/disabled server names")
	}
	entry := MCPEntry{Name: "new", Command: "fixture", Agents: []string{"codex"}}
	if err := SaveMCP(dir, entry); err != nil {
		t.Fatal(err)
	}
	mcpFixtureWrite(t, cwd, ".codex/config.toml", "[mcp_servers.NEW]\ncommand = 'project'\n")
	if _, err := ActiveMCP(dir, cwd, "codex"); err == nil {
		t.Fatal("project-native override was allowed")
	}
	mcpFixtureWrite(t, cwd, ".codex/config.toml", "[mcp_servers.NEW\nsecret='NEVER_ECHO'\n")
	if _, err := ActiveMCP(dir, cwd, "codex"); err == nil || strings.Contains(err.Error(), "NEVER_ECHO") {
		t.Fatal("bad config not isolated")
	}
	entry.Project = cwd
	if err := SaveMCP(dir, entry); err == nil {
		t.Fatal("unverifiable target accepted")
	}
	entry.Agents = []string{"pi"}
	if err := SaveMCP(dir, entry); err != nil {
		t.Fatal("unrelated agent blocked", err)
	}
	data, err := os.ReadFile(MCPPath(dir))
	if err != nil {
		t.Fatal(err)
	}
	if err := SaveMCPBatch(dir, []MCPEntry{{Name: "valid", Command: "ok"}, {Name: "myade", Command: "no"}}); err == nil {
		t.Fatal("invalid batch saved")
	}
	after, err := os.ReadFile(MCPPath(dir))
	if err != nil || string(data) != string(after) {
		t.Fatal("partial batch write")
	}
	mcpFixtureWrite(t, dir, "mcp.json", "malformed")
	if SaveMCP(dir, entry) == nil || DeleteMCP(dir, "new", cwd) == nil {
		t.Fatal("overwriting damaged store")
	}
	after, _ = os.ReadFile(MCPPath(dir))
	if string(after) != "malformed" {
		t.Fatal("damaged config unexpectedly overwritten")
	}
}

func TestMCPDiscoverRejectsLinkedDirectory(t *testing.T) {
	_, dir, cwd := mcpFixture(t)
	elsewhere := t.TempDir()
	mcpFixtureWrite(t, elsewhere, "mcp.json", `{"mcpServers":{"linked":{"command":"unwanted"}}}`)
	if err := os.Symlink(elsewhere, filepath.Join(cwd, ".pi")); err != nil {
		t.Skip("cannot create test links")
	}
	got, warnings := ListMCP(dir, cwd)
	if len(got) != 0 || len(warnings) == 0 || CheckNativeMCP(cwd, "pi", "new") == nil {
		t.Fatal("directory link bypassed native discovery guard")
	}
}

func TestMCPPasteRoundTrip(t *testing.T) {
	for _, input := range []string{
		`{"name":"foo","command":"fixture","args":["first","second"]}`,
		`{"servers":{"foo":{"type":"streamable-http","url":"https://example.invalid/mcp"}}}`,
		`[{"name":"foo","command":"fixture"}]`,
		`{"mcp":{"foo":{"type":"local","command":["fixture","x"]}}}`,
		`{"mcp_servers":{"foo":{"url":"https://example.invalid","env_http_headers":{"X-Test":"TEST_NAME"}}}}`,
		"[mcp_servers.foo]\ncommand='fixture'\nargs=['a']\nenv_vars=['TEST_NAME']\n",
		"[[mcp_servers]]\nname='foo'\ncommand='fixture'\n",
	} {
		entries, err := ParseMCP(input)
		if err != nil || len(entries) != 1 || entries[0].Name != "foo" {
			t.Fatalf("parse failed: %v", err)
		}
		b, err := json.Marshal(MCPForEdit(entries[0]))
		if err != nil {
			t.Fatal(err)
		}
		roundtrip, err := ParseMCP(string(b))
		if err != nil || len(roundtrip) != 1 {
			t.Fatal("editor roundtrip failed", err)
		}
		after, _ := json.Marshal(roundtrip[0])
		if string(after) != string(b) {
			t.Fatal("lossy edit")
		}
	}
}

func TestMCPNativeProviderOptionsAndRouting(t *testing.T) {
	home, dir, cwd := mcpFixture(t)
	t.Setenv("MYADE_OPTIONAL_VALUE", "runtime-only")
	mcpFixtureWrite(t, home, ".codex/config.toml", `
[mcp_servers.local]
command="fixture"
env_vars=["MYADE_OPTIONAL_VALUE","MYADE_ABSENT_F5EC0"]
startup_timeout_sec=30
[mcp_servers.browser]
command="browser"
[mcp_servers.browser.tools.inspect]
approval_mode="approve"
`)
	mcpFixtureWrite(t, home, ".pi/agent/mcp.json", `{"mcpServers":{
 "office":{"command":"office","exposure":"direct"},
 "broken":{"command":"C:\\fixture\runtime\node.exe","exposure":"direct"}
 }}`)
	entries, warnings := ListMCP(dir, cwd)
	if len(entries) != 4 || len(warnings) != 1 || !strings.Contains(warnings[0], "broken") {
		t.Fatalf("found %d warnings %v", len(entries), warnings)
	}
	for _, e := range entries {
		e.Agents = []string{"claude-code"}
		if e.Name == "broken" {
			if e.Issue == "" || e.Command != "" || SaveMCP(dir, e) == nil {
				t.Fatal("damaged command importable")
			}
			continue
		}
		if err := SaveMCP(dir, e); err != nil {
			t.Fatal(err)
		}
	}
	active, err := ActiveMCP(dir, cwd, "claude-code")
	if err != nil || len(active) != 3 {
		t.Fatal(len(active), err)
	}
	for _, e := range active {
		if e.Name == "local" && (len(e.Env) != 1 || e.Env["MYADE_OPTIONAL_VALUE"] != "runtime-only") {
			t.Fatal("optional env forwarding failed")
		}
	}
	b, err := os.ReadFile(MCPPath(dir))
	if err != nil || strings.Contains(string(b), "runtime-only") {
		t.Fatal("runtime value persisted")
	}
}
