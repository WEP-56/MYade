package phone

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

const sampleSend = `{"id":"room","text":"  继续  ","requestId":"abcdefgh12345678"}`
const sampleResolve = `{"id":"room","decision":"allow","requestId":"abcdefgh12345679","actionId":"abcdefghijklmnop"}`

func TestPhoneAccessOptIn(t *testing.T) {
	f := testService(t)
	grant := f.pair(t, true, true)
	id := f.View().Devices[0].ID
	var applied []Action
	f.Handle(func(_ context.Context, run func() int) int { return run() }, func(cmd Action) int {
		applied = append(applied, cmd)
		return 200
	})
	check := func(path, body string, want int) {
		t.Helper()
		got, b := f.send("POST", "/v1/chat/"+path, grant.Token, body)
		if got != want {
			t.Fatalf("%s got %d want %d", path, got, want)
		}
		if got == 200 && strings.TrimSpace(string(b)) != `{"accepted":true}` {
			t.Fatal("missing confirmation")
		}
	}
	ping := func(want Access) {
		t.Helper()
		n, b := f.send("POST", "/v1/ping", grant.Token, "")
		var got result
		if n != 200 || json.Unmarshal(b, &got) != nil || got.Access != want || got.Token != "" {
			t.Fatal("grants mismatch")
		}
	}
	ping(Access{})
	check("send", sampleSend, 403)
	check("resolve", sampleResolve, 403)
	if err := f.SetAccess(id, Access{SendEnabled: true}); err != nil {
		t.Fatal(err)
	}
	ping(Access{SendEnabled: true})
	check("send", sampleSend, 200)
	check("send", sampleSend, 409)
	check("resolve", sampleResolve, 403)
	if err := f.SetAccess(id, Access{ResolveEnabled: true}); err != nil {
		t.Fatal(err)
	}
	ping(Access{ResolveEnabled: true})
	check("send", sampleSend, 403)
	check("resolve", sampleResolve, 200)
	check("resolve", sampleResolve, 409)
	if len(applied) != 2 || applied[0].Text != "继续" || applied[1].Decision != "allow" {
		t.Fatal(applied)
	}
	f.mu.Lock()
	stored, err := load(f.path)
	f.mu.Unlock()
	if err != nil || stored.Devices[0].Access != (Access{ResolveEnabled: true}) {
		t.Fatal("grants not persisted")
	}
	if f.Revoke(id, false) != nil || f.SetAccess(id, Access{SendEnabled: true}) == nil {
		t.Fatal("re-enabled revoked connection")
	}
	check("send", sampleSend, 401)
}
func TestPhoneAccessRecheckAtUIDispatch(t *testing.T) {
	f := testService(t)
	grant := f.pair(t, true, false)
	id := f.View().Devices[0].ID
	acts := make(chan struct{}, 1)
	queued := make(chan struct{}, 1)
	release := make(chan struct{})
	f.Handle(func(ctx context.Context, run func() int) int {
		queued <- struct{}{}
		select {
		case <-release:
			return run()
		case <-ctx.Done():
			return 503
		}
	}, func(Action) int { acts <- struct{}{}; return 200 })
	if f.SetAccess(id, Access{SendEnabled: true}) != nil {
		t.Fatal("failed to grant")
	}
	result := make(chan int, 1)
	go func() { status, _ := f.send("POST", "/v1/chat/send", grant.Token, sampleSend); result <- status }()
	select {
	case <-queued:
	case <-time.After(2 * time.Second):
		t.Fatal("not queued")
	}
	if f.SetAccess(id, Access{}) != nil || f.SetAccess(id, Access{SendEnabled: true}) != nil {
		t.Fatal("failed to change grant")
	}
	close(release)
	if <-result != 403 || len(acts) != 0 {
		t.Fatal("a stale queued action survived revocation")
	}
}
func TestPhoneActionSchema(t *testing.T) {
	for _, text := range []string{"", "    ", " /model", "/", "x\x00", "abc\u007f", strings.Repeat("测", 4001)} {
		b, _ := json.Marshal(map[string]string{"id": "c", "text": text, "requestId": "abcdefgh12345678"})
		if _, ok := parseAction(b, false); ok {
			t.Fatal("accepted invalid text")
		}
	}
	for _, body := range []string{sampleResolve, `{"id":"c","text":"ok","requestId":"xyz"}`, sampleSend + " {}", strings.Replace(sampleSend, "继续", "/usage", 1), strings.Replace(sampleSend, "}", `,"path":"other"}`, 1)} {
		if _, ok := parseAction([]byte(body), false); ok {
			t.Fatal("accepted invalid send payload")
		}
	}
	for _, body := range []string{sampleSend, strings.Replace(sampleResolve, "allow", "always", 1), strings.Replace(sampleResolve, "allow", "answer", 1), strings.Replace(sampleResolve, "}", `,"answers":{}}`, 1), strings.Replace(sampleResolve, "}", `,"answers":null}`, 1)} {
		if _, ok := parseAction([]byte(body), true); ok {
			t.Fatal("accepted invalid response payload")
		}
	}
	valid := strings.Replace(strings.Replace(sampleResolve, "allow", "answer", 1), "}", `,"answers":{"text":"agreed","choices":[]}}`, 1)
	if _, ok := parseAction([]byte(valid), true); !ok {
		t.Fatal("valid answer refused")
	}
}
