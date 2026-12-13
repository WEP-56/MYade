package app

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"myade/internal/agent"
	"myade/internal/data"
)

func discoveryFixture(t *testing.T) (root string, dir func(string) string, write func(string, string)) {
	t.Helper()
	root = t.TempDir()
	for k, v := range map[string]string{
		"HOME": root, "USERPROFILE": root, "CODEX_HOME": filepath.Join(root, "codex"), "CLAUDE_CONFIG_DIR": filepath.Join(root, "claude"),
		"PI_CODING_AGENT_DIR": filepath.Join(root, "pi"), "PI_CODING_AGENT_SESSION_DIR": "",
		"XDG_DATA_HOME": filepath.Join(root, "data"), "OPENCODE_DB": "", "ANTIGRAVITY_GEMINI_DIR": filepath.Join(root, "gemini"),
	} {
		t.Setenv(k, v)
	}
	dir = func(sub string) string {
		t.Helper()
		p := filepath.Join(root, sub)
		if err := os.MkdirAll(p, 0700); err != nil {
			t.Fatal(err)
		}
		return p
	}
	write = func(sub, contents string) {
		t.Helper()
		dir(filepath.Dir(sub))
		if err := os.WriteFile(filepath.Join(root, sub), []byte(contents), 0600); err != nil {
			t.Fatal(err)
		}
	}
	return
}

func TestWorkspaceDiscoveryImport(t *testing.T) {
	home, dir, write := discoveryFixture(t)
	original, shared, hidden, stale, off, extra := dir("original"), dir("设计 资料"), dir("hidden"), dir("stale"), dir("off"), dir("extra")
	write("codex/config.toml", fmt.Sprintf("[projects.%q]\ntrust_level=\"trusted\"\n[projects.%q]\ntrust_level=\"trusted\"\n", shared, original))
	write("codex/.codex-global-state.json", fmt.Sprintf(`{"electron-saved-workspace-roots":[%q,%q,%q,"%s"], "unrelated":%q}`, shared, hidden, stale, "relative", extra))
	write("claude/.claude.json", fmt.Sprintf(`{"projects":{%q:{"mcpServers":{}},%q:{},%q:{},%q:{}}}`, shared, off, filepath.Join(home, "missing"), filepath.Join(home, "codex", "config.toml")))
	write("pi/settings.json", `{"sessionDir":"~/custom"}`)
	write("custom/--shared--/1.jsonl", fmt.Sprintf("{\"type\":\"session\",\"cwd\":%q}\n{\"type\":\"message\",\"cwd\":%q}\n", shared, extra))
	write("custom/--ignored--/bad.jsonl", fmt.Sprintf(`{"type":"message","cwd":%q}`, extra))
	write("custom/nested/unrelated.jsonl", fmt.Sprintf(`{"type":"session","cwd":%q}`, extra))
	a := New()
	defer a.Close()
	a.projects = []data.Project{{ID: "current", Name: "Old", Path: original}, {ID: "was-hidden", Name: "Renamed", Path: hidden, Hidden: true}}
	a.activeConv.Set("conversation")
	a.draftProject.Set("current")
	enabled := map[string]bool{agent.Codex: true, agent.Claude: true, agent.Pi: true}
	result := discoverWorkspaces(t.Context(), enabled, a.projects)
	if len(result.Rows) != 4 || len(result.Notes) != 0 {
		t.Fatalf("unexpected rows %v, notes %v", result.Rows, result.Notes)
	}
	for _, row := range result.Rows {
		switch row.Path {
		case shared:
			if row.Name != "设计 资料" || !slices.Equal(row.Agents, []string{agent.Codex, agent.Claude, agent.Pi}) {
				t.Fatalf("shared: %+v", row)
			}
		case hidden, stale, off:
		default:
			t.Fatalf("unverified row %+v", row)
		}
	}
	if err := os.Rename(stale, stale+".old"); err != nil {
		t.Fatal(err)
	}
	dir("stale")
	enabled[agent.Claude] = false
	selected := map[string]bool{hidden: true, shared: true, stale: true, off: true, extra: true}
	if n, skip := a.importDiscoveredWorkspaces(result, selected, enabled); n != 2 || skip != 2 {
		t.Fatalf("added %d, skipped %d", n, skip)
	}
	if len(a.projects) != 3 || a.projects[0].ID != "current" || a.projects[1].ID != "was-hidden" || a.projects[1].Name != "Renamed" || a.projects[1].Hidden || a.projects[2].Path != shared || a.activeConv.Peek() != "conversation" || a.draftProject.Peek() != "current" || len(a.convs) != 0 {
		t.Fatalf("bad state: %+v", a.projects)
	}
	if n, _ := a.importDiscoveredWorkspaces(result, selected, enabled); n != 0 {
		t.Fatal("duplicated projects")
	}
	only := discoverWorkspaces(t.Context(), enabled, a.projects)
	if len(only.Rows) != 1 || only.Rows[0].Path != stale {
		t.Fatalf("disabled/known leaked: %v", only.Rows)
	}
	if n, _ := a.importDiscoveredWorkspaces(only, nil, enabled); n != 0 {
		t.Fatal("imported unchecked project")
	}
}

func TestWorkspaceDiscoveryLimits(t *testing.T) {
	home, dir, write := discoveryFixture(t)
	p := dir("real")
	bad := []string{"relative", "//host/share", p + string(os.PathSeparator) + ".." + string(os.PathSeparator) + "real"}
	if err := os.Symlink(p, filepath.Join(home, "linked")); err == nil {
		bad = append(bad, filepath.Join(home, "linked"), filepath.Join(home, "linked", "nested"))
		dir("real/nested")
	}
	data, _ := json.Marshal(bad)
	write("codex/.codex-global-state.json", `{"electron-saved-workspace-roots":`+string(data)+"}")
	write("claude/.claude.json", `{"projects":{"unreadable-sensitive-key":`)
	write("pi/sessions/bad.jsonl", strings.Repeat(" ", 8193)+fmt.Sprintf(`{"type":"session","cwd":%q}`, p))
	enabled := map[string]bool{agent.Codex: true, agent.Claude: true, agent.Pi: true, agent.Antigravity: true}
	res := discoverWorkspaces(t.Context(), enabled, nil)
	if len(res.Rows) != 0 || res.Notes[agent.Antigravity] == "" || res.Notes[agent.Claude] == "" || strings.Contains(fmt.Sprint(res.Notes), "sensitive-key") {
		t.Fatalf("unexpected result: %v %v", res.Rows, res.Notes)
	}
	projects := make([]string, workspaceSourceLimit+1)
	for i := range projects {
		projects[i] = dir(fmt.Sprint(i))
	}
	data, _ = json.Marshal(projects)
	write("codex/.codex-global-state.json", `{"electron-saved-workspace-roots":`+string(data)+"}")
	write("claude/.claude.json", fmt.Sprintf(`{"projects":{%q:{}}}`, p))
	res = discoverWorkspaces(t.Context(), enabled, nil)
	if len(res.Rows) != workspaceSourceLimit || res.Notes[agent.Codex] == "" || res.Notes[agent.Claude] == "" {
		t.Fatalf("limit: %d %+v", len(res.Rows), res.Notes)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if len(discoverWorkspaces(ctx, enabled, nil).Rows) > 0 {
		t.Fatal("did not honor cancellation")
	}
}

func TestWorkspaceDiscoverySQLite(t *testing.T) {
	_, dir, _ := discoveryFixture(t)
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not installed")
	}
	db := filepath.Join(dir("data/opencode"), "opencode.db")
	agy := filepath.Join(dir("gemini/antigravity-cli"), "conversation_summaries.db")
	p := dir("共享 & preview")
	local := filepath.ToSlash(p)
	if runtime.GOOS == "windows" {
		local = "/" + local
	}
	uri := (&url.URL{Scheme: "file", Path: local}).String()
	cmd := exec.Command(node, "--no-warnings", "-e", `
 const {DatabaseSync}=require("node:sqlite");
 const [oc,agy,dir,uri]=process.argv.slice(1);
 const a=new DatabaseSync(oc);
 a.exec("CREATE TABLE session(directory TEXT); CREATE TABLE session_v2(directory TEXT)");
 a.prepare("INSERT INTO session_v2 VALUES(?)").run(dir);a.close();
 const b=new DatabaseSync(agy);
 b.exec("CREATE TABLE conversation_summaries(workspace_uris TEXT)");
 b.prepare("INSERT INTO conversation_summaries VALUES(?)").run(JSON.stringify(["file://network/share","file:////server/path",uri]));b.close();
 `, db, agy, p, uri)
	cmd.Env = []string{"NO_COLOR=1"}
	if out, err := cmd.CombinedOutput(); err != nil {
		if strings.Contains(string(out), "ERR_UNKNOWN_BUILTIN_MODULE") {
			t.Skip("node:sqlite unavailable")
		}
		t.Fatalf("%v %s", err, out)
	}
	t.Setenv("NODE_OPTIONS", "--require=nonexistent-module")
	res := discoverWorkspaces(t.Context(), map[string]bool{agent.OpenCode: true, agent.Antigravity: true}, nil)
	if len(res.Rows) != 1 || res.Rows[0].Path != p || !slices.Equal(res.Rows[0].Agents, []string{agent.OpenCode, agent.Antigravity}) || len(res.Notes) != 0 {
		t.Fatalf("SQLite rows %v, notes %v", res.Rows, res.Notes)
	}
	for _, path := range []string{db, agy} {
		entries, err := os.ReadDir(filepath.Dir(path))
		if err != nil || len(entries) != 1 {
			t.Fatalf("native database modified: %v %v", err, entries)
		}
	}
	t.Setenv("PATH", dir("no-node"))
	res = discoverWorkspaces(t.Context(), map[string]bool{agent.OpenCode: true}, nil)
	if len(res.Rows) != 0 || len(res.Notes) != 1 || res.Notes[agent.OpenCode] == "" {
		t.Fatalf("missing runtime: %v", res.Notes)
	}
}
