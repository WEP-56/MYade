package designhost

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"myade/internal/myademcp"
)

func TestRendererOrigin(t *testing.T) {
	h := testHost(t, t.TempDir())
	for _, tc := range []struct {
		url, origin string
		status      int
	}{
		{h.URL() + "rpc", h.origin, 200},
		{h.origin + "/rpc", h.origin, 404},
		{h.URL() + "rpc", "", 403},
		{h.URL() + "rpc", "http://127.0.0.1:5173", 403},
	} {
		req, err := http.NewRequestWithContext(t.Context(), "POST", tc.url, strings.NewReader(`{"method":"projects"}`))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Origin", tc.origin)
		req.Header.Set("Content-Type", "application/json")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != tc.status || resp.Header.Get("Access-Control-Allow-Origin") != "" {
			t.Fatalf("unexpected rpc response: %v", resp)
		}
	}
	req, err := http.NewRequestWithContext(t.Context(), "GET", h.URL(), nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	if err != nil || string(b) != "design-test" || resp.Header.Get("Referrer-Policy") != "no-referrer" {
		t.Fatalf("renderer: %q, %v", b, err)
	}
}

func TestScopedSDK(t *testing.T) {
	cwd := t.TempDir()
	other := t.TempDir()
	h := testHost(t, cwd)
	dir := filepath.Join(cwd, "示例.vetd")
	file := filepath.Join(dir, "design.json")
	mustCall(t, h, "fs.writeFile", []string{file, `{"frames":[]}`})
	mustCall(t, h, "fs.writeFile", []string{filepath.Join(dir, "assets", "a.webp"), "YQ==", "base64"})
	mustCall(t, h, "storage.writeFile", []string{"covers/示例.webp", "YQ==", "base64"})
	if got := mustCall(t, h, "storage.readFile", []string{"covers/示例.webp", "base64"}); got != "YQ==" {
		t.Fatal(got)
	}
	mustCall(t, h, "fs.writeFile", []string{file, "{}"})
	result := mustCall(t, h, "fs.readFile", []string{file}).(map[string]string)
	if result["content"] != "{}" {
		t.Fatal(result)
	}
	for _, name := range []string{"unrelated.go", "notes.env", "demo.vetdz"} {
		if err := os.WriteFile(filepath.Join(cwd, name), []byte("a"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct {
		path  string
		count int
	}{{cwd, 2}, {dir, 2}} {
		files := mustCall(t, h, "fs.listFilesRecursive", []string{tc.path}).([]map[string]string)
		if len(files) != tc.count {
			t.Fatal(files)
		}
	}
	if err := h.Open(filepath.Join(cwd, "demo.vetdz")); err != nil {
		t.Fatal(err)
	}
	if ev := mustCall(t, h, "tools.next", nil).(event); ev.Name != "$open" {
		t.Fatalf("lost startup event: %v", ev)
	}
	if err := os.Symlink(other, filepath.Join(dir, "link")); err != nil {
		t.Log("symlink creation unavailable", err)
	}
	for _, tc := range []struct {
		method string
		args   any
	}{
		{"fs.delete", []string{cwd}},
		{"fs.delete", []string{dir}},
		{"fs.readFile", []string{filepath.Join(cwd, "notes.env")}},
		{"fs.writeFile", []string{filepath.Join(cwd, "unrelated.go"), ""}},
		{"fs.writeFile", []string{filepath.Join(other, "x.vetd", "design.json"), ""}},
		{"fs.writeFile", []string{dir + "/../unrelated.go", "bad"}},
		{"storage.writeFile", []string{"../outside", "bad"}},
		{"engine.start", map[string]string{"path": cwd}},
		{"engine.build", map[string]string{"path": dir, "outDir": cwd}},
		{"history.run", map[string]any{"path": dir, "request": map[string]string{"cmd": "checkout", "sha": "../other"}}},
		{"capture", map[string]string{"url": "https://example.invalid"}},
		{"command.run", map[string]string{"path": dir}},
	} {
		b, _ := json.Marshal(tc.args)
		if _, err := h.invoke(t.Context(), tc.method, b); err == nil {
			t.Fatalf("unexpectedly allowed %s %s", tc.method, b)
		}
	}
	if _, err := os.Lstat(filepath.Join(dir, "link")); err == nil {
		if _, err := h.scope(filepath.Join(dir, "link", "test.txt"), false); err == nil {
			t.Fatal("followed link")
		}
	}
	mustCall(t, h, "active", map[string]string{"path": dir})
	if h.Active() != dir {
		t.Fatal("did not switch design")
	}
	h.SetProjects([]string{other}, other)
	if h.Active() != "" {
		t.Fatal("retained old selection")
	}
	if _, err := h.scope(file, false); err == nil {
		t.Fatal("retained removed project")
	}
}

func TestToolRoundTrip(t *testing.T) {
	cwd := t.TempDir()
	h := testHost(t, cwd)
	first, second := filepath.Join(cwd, "one.vetd"), filepath.Join(cwd, "two.vetd")
	for _, dir := range []string{first, second} {
		mustCall(t, h, "fs.createDirectory", []string{dir})
	}
	mustCall(t, h, "tools.register", []myademcp.DesignTool{
		{Name: "vetd_status", Description: "Status", InputSchema: json.RawMessage(`{"type":"object"}`)},
		{Name: "vetd_create", Description: "Create", InputSchema: json.RawMessage(`{"type":"object"}`)},
	})
	mustCall(t, h, "active", map[string]string{"path": first})
	if h.DesignBinding(t.TempDir()) != "" || len(h.DesignTools(t.TempDir())) != 0 || len(h.DesignTools(cwd)) != 2 {
		t.Fatal("workspace mismatch")
	}
	initial := h.DesignBinding(cwd)
	limit, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	stale := myademcp.WithDesignBinding(limit, initial)
	creator := myademcp.WithDesignBinding(limit, initial)
	if _, err := h.CallDesignTool(stale, cwd, "vetd_status", json.RawMessage(`{"design":"two.vetd"}`)); !errors.Is(err, errScope) {
		t.Fatalf("cross-design: %v", err)
	}
	call := func(ctx context.Context, name string) chan error {
		done := make(chan error, 1)
		go func() { _, err := h.CallDesignTool(ctx, cwd, name, json.RawMessage("{}")); done <- err }()
		return done
	}
	read := func() event {
		ev, err := h.invoke(limit, "tools.next", nil)
		if err != nil {
			t.Fatal(err)
		}
		return ev.(event)
	}
	old := call(stale, "vetd_status")
	read()
	created := call(creator, "vetd_create")
	event := read()
	mustCall(t, h, "active", map[string]string{"path": second, "toolId": event.ID})
	mustCall(t, h, "tools.resolve", map[string]any{"id": event.ID, "result": map[string]any{"content": []any{}}})
	if err := <-old; err == nil {
		t.Fatal("did not reject stale call")
	}
	if err := <-created; err != nil {
		t.Fatal(err)
	}
	if h.DesignBinding(cwd) == initial || myademcp.DesignBinding(creator) != h.DesignBinding(cwd) || myademcp.DesignBinding(stale) != initial {
		t.Fatal("only creator may follow new document")
	}
	if _, err := h.CallDesignTool(stale, cwd, "vetd_status", json.RawMessage("{}")); !errors.Is(err, errInactive) {
		t.Fatal(err)
	}
	follow := call(creator, "vetd_status")
	ok := read()
	mustCall(t, h, "tools.resolve", map[string]any{"id": ok.ID, "result": map[string]any{"content": []any{}}})
	if err := <-follow; err != nil {
		t.Fatal(err)
	}
}
