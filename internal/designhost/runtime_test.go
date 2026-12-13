package designhost

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

func testHost(t *testing.T, project string) *Host {
	t.Helper()
	h, err := Start(Options{Assets: fstest.MapFS{"index.html": &fstest.MapFile{Data: []byte("design-test")}}, DataDir: t.TempDir(), Projects: []string{project}, CWD: project})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { h.Close() })
	return h
}
func mustCall(t *testing.T, h *Host, method string, arg any) any {
	t.Helper()
	b, err := json.Marshal(arg)
	if err != nil {
		t.Fatal(err)
	}
	result, err := h.invoke(t.Context(), method, b)
	if err != nil {
		t.Fatalf("%s: %v", method, err)
	}
	return result
}
func TestNodeRuntime(t *testing.T) {
	if os.Getenv("MYADE_DESIGN_NODE_TEST") != "1" {
		t.Skip("set MYADE_DESIGN_NODE_TEST=1 to use local Node/npm and install the pinned engine")
	}
	project := t.TempDir()
	dir := filepath.Join(project, "我的日程 test.vetd")
	h := testHost(t, project)
	file := func(name, data string) { mustCall(t, h, "fs.writeFile", []string{filepath.Join(dir, name), data}) }
	file("design.json", `{"frames":[]}`)
	file("theme.css", ":root{--paper:#f7fbff;}")
	file("frames/home.tsx", "export default function Home(){return <div>One</div>}")
	history := func(cmd string, options map[string]string) map[string]any {
		if options == nil {
			options = map[string]string{}
		}
		options["cmd"] = cmd
		raw := mustCall(t, h, "history.run", map[string]any{"path": dir, "request": options}).(json.RawMessage)
		var result map[string]any
		if err := json.Unmarshal(raw, &result); err != nil {
			t.Fatal(err)
		}
		return result
	}
	history("init", nil)
	first := history("commit", map[string]string{"title": "初稿"})["commit"].(map[string]any)["sha"].(string)
	file("frames/home.tsx", "export default function Home(){return <div>Two</div>}")
	history("commit", map[string]string{"title": "Second"})
	if n := len(history("log", nil)["commits"].([]any)); n != 2 {
		t.Fatal(n)
	}
	history("restore", map[string]string{"sha": first})
	restored, err := os.ReadFile(filepath.Join(dir, "frames/home.tsx"))
	if err != nil || !strings.Contains(string(restored), "One") {
		t.Fatalf("restore: %s %v", restored, err)
	}
	history("pack", nil)
	other := filepath.Join(project, "imported.vetd")
	pack := mustCall(t, h, "fs.readBinaryFile", []string{filepath.Join(dir, ".history-pack.zip")}).(map[string]any)
	mustCall(t, h, "fs.writeFile", []string{filepath.Join(other, ".history-pack.zip"), pack["data"].(string), "base64"})
	mustCall(t, h, "history.run", map[string]any{"path": other, "request": map[string]string{"cmd": "unpack"}})
	if _, err = os.Stat(filepath.Join(other, ".history", "HEAD")); err != nil {
		t.Fatal(err)
	}
	t.Log("history init, commit, log, restore, pack and unpack succeeded")
	a := map[string]string{"path": dir}
	e := mustCall(t, h, "engine.start", a).(*engine)
	t.Log("Vite ready")
	if h.ownsEngine("http://127.0.0.1:1/") || !h.ownsEngine(e.URL) {
		t.Fatal("capture ownership")
	}
	if second := mustCall(t, h, "engine.start", a).(*engine); second != e {
		t.Fatal("duplicate Vite process")
	}
	get := func(path, find string) {
		t.Helper()
		req, err := http.NewRequestWithContext(t.Context(), "GET", e.URL+path, nil)
		if err != nil {
			t.Fatal(err)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, err := io.ReadAll(resp.Body)
		if err != nil || resp.StatusCode != 200 || !strings.Contains(string(b), find) {
			t.Fatalf("%s %d %v %.600s", path, resp.StatusCode, err, b)
		}
	}
	get("", "/src/main.tsx")
	get("src/main.tsx", "frameLoaders")
	get("@fs/"+filepath.ToSlash(filepath.Join(dir, "frames/home.tsx")), "One")
	file("frames/home.tsx", "export default function Home(){return <div>Three</div>}")
	time.Sleep(350 * time.Millisecond)
	get("@fs/"+filepath.ToSlash(filepath.Join(dir, "frames/home.tsx")), "Three")
	t.Log("live file update succeeded")
	out := filepath.Join(dir, ".vetd-build")
	mustCall(t, h, "engine.build", map[string]string{"path": dir, "outDir": out})
	if _, err := os.Stat(filepath.Join(out, "index.html")); err != nil {
		t.Fatal(err)
	}
	t.Log("export build succeeded")
	mustCall(t, h, "engine.stop", a)
	ctx, cancel := context.WithTimeout(t.Context(), 6*time.Second)
	defer cancel()
	select {
	case <-e.done:
	case <-ctx.Done():
		t.Fatal("engine did not exit")
	}
}
