package agent

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestAgyRetryLog(t *testing.T) {
	home := t.TempDir()
	c := Config{env: map[string]string{"HOME": home, "USERPROFILE": home}}
	dir := filepath.Join(home, ".gemini", "antigravity-cli", "log")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	path := filepath.Join(dir, "acp-server-"+start.Format("20060102_150405")+"-123.log")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	write := func(line string) {
		t.Helper()
		if _, err := f.WriteString(line); err != nil {
			t.Fatal(err)
		}
	}
	const prefix = "I1212 15:18:55.578649     763 machine_generate.go:598] Run: attempt "
	const busy = prefix + "1 failed (Error 429, Message: Bearer example-private, Status: RESOURCE_EXHAUSTED, Details: []), retrying in 4s\n"
	const down = prefix + `2 failed (request failed (code 503): {"error":{"code":"model_not_found","message":"example-private"}}), retrying in 5.225061538s` + "\r\n"
	write(busy)
	if agyProcessLog(c, 124, start) != "" || agyProcessLog(c, 123, start) != path {
		t.Fatal("wrong log selected")
	}
	r := watchAgyRetries(path)
	defer r.close()
	if r.tick == nil || r.next() != "" {
		t.Fatal("replayed previous turn")
	}
	write("E1212 15:17:32.233173  274 errorreport.go:282] conversation title generation failed: request failed (code 503)\n")
	write(busy[:55])
	if r.next() != "" {
		t.Fatal("unrelated or incomplete line")
	}
	write(busy[55:])
	if got := r.next(); got != "HTTP 429 · 请求受限 · 第 1 次重试（等待 4 秒）" {
		t.Fatal(got)
	}
	write(down)
	if got := r.next(); got != "HTTP 503 · 模型不可用 · 第 2 次重试（等待 5.2 秒）" {
		t.Fatal(got)
	}
	if r.next() != "" {
		t.Fatal("duplicate retry")
	}
	r.close()
	if r.tick != nil || watchAgyRetries("").tick != nil {
		t.Fatal("unexpected watcher")
	}
}
