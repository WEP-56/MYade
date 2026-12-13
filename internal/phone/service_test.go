package phone

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type fixture struct {
	*Service
	*httptest.Server
	changed chan struct{}
}

func testService(t *testing.T) *fixture {
	t.Helper()
	changed := make(chan struct{}, 16)
	path := filepath.Join(t.TempDir(), "phone.dat")
	s, err := Open(path, "0.1.0", func() {
		select {
		case changed <- struct{}{}:
		default:
		}
	}, func(ctx context.Context, id string) (any, bool) {
		if id == "" {
			return map[string]string{"state": "working"}, true
		}
		return map[string]string{"title": "sample"}, id == "chat"
	})
	if err != nil {
		t.Fatal(err)
	}
	if s.listen != nil || s.timer != nil {
		t.Fatal("listener/timer without consent")
	}
	for _, ip := range []string{"0.0.0.0", "::", "127.0.0.1", "203.0.113.1"} {
		if s.Begin(netip.MustParseAddr(ip)) == nil {
			t.Fatal("accepted external address")
		}
	}
	// The UI supplies a private address. Substitute an already open loopback
	// listener to exercise offer generation without binding a LAN port.
	s.listen, err = net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	s.address = netip.MustParseAddr("192.168.25.42")
	if _, err = s.data.identity(); err != nil {
		t.Fatal(err)
	}
	if err = s.Begin(s.address); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewTLSServer(s)
	t.Cleanup(func() { s.Close(); server.Close() })
	return &fixture{s, server, changed}
}
func (f *fixture) send(method, path, token, body string) (int, []byte) {
	req, _ := http.NewRequest(method, f.URL+path, strings.NewReader(body))
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := f.Client().Do(req)
	if err != nil {
		return 0, nil
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, b
}
func (f *fixture) pair(t *testing.T, approve, remember bool) result {
	t.Helper()
	code := f.View().Code
	raw, err := base64.RawURLEncoding.DecodeString(code)
	hash := sha256.Sum256(f.data.Certificate)
	if err != nil || len(raw) != 18 || !bytes.Equal(raw[:4], f.address.AsSlice()) || !bytes.Equal(raw[4:14], hash[:10]) {
		t.Fatal("offer layout")
	}
	body := `{"code":"` + code + `","name":"Pixel 9","check":"002419"}`
	done := make(chan int, 1)
	var got result
	go func() { status, b := f.send("POST", "/v1/pair", "", body); _ = json.Unmarshal(b, &got); done <- status }()
	select {
	case <-f.changed:
	case <-time.After(4 * time.Second):
		t.Fatal("no desktop consent")
	}
	p := f.View().Pending
	if p.Name != "Pixel 9" || p.Check != "002419" || f.View().Code != "" {
		t.Fatal("invalid consent")
	}
	if err := f.Decide("stale", true, true); err == nil {
		t.Fatal("stale consent")
	}
	if status, _ := f.send("POST", "/v1/pair", "", body); status != 409 {
		t.Fatal("pending replaced")
	}
	if err := f.Decide(p.ID, approve, remember); err != nil {
		t.Fatal(err)
	}
	select {
	case status := <-done:
		if approve && (status != 200 || len(got.Token) != 43 || got.Remember != remember || got.Version != "0.1.0") {
			t.Fatal("grant", status)
		}
		if !approve && (status != 403 || got.Token != "") {
			t.Fatal("denied but granted", status)
		}
	case <-time.After(4 * time.Second):
		t.Fatal("pair request stuck")
	}
	if status, _ := f.send("POST", "/v1/pair", "", body); status != 403 {
		t.Fatal("reused consumed offer")
	}
	return got
}

func TestMobileLANConsentLifecycle(t *testing.T) {
	f := testService(t)
	for _, path := range []string{"/v1/snapshot", "/v1/chat?id=chat"} {
		if status, _ := f.send("GET", path, "", ""); status != 401 {
			t.Fatal(status)
		}
	}
	res := f.pair(t, true, true)
	stored, err := os.ReadFile(f.path)
	if err != nil || bytes.Contains(stored, []byte(res.Token)) {
		t.Fatal("plaintext token")
	}
	persisted, err := load(f.path)
	if err != nil || len(persisted.Devices) != 1 || persisted.Devices[0].Trust != digest(res.Token) {
		t.Fatal("missing persistent trust")
	}
	// Restart with the same persisted identity but no spare network listeners.
	f.mu.Lock()
	f.data = persisted
	f.mu.Unlock()
	if f.View().Devices[0].Online {
		t.Fatal("online before resume")
	}
	if status, _ := f.send("POST", "/v1/ping", res.Token, ""); status != 200 || !f.View().Devices[0].Online {
		t.Fatal("resume")
	}
	if status, b := f.send("GET", "/v1/snapshot", res.Token, ""); status != 200 || !bytes.Contains(b, []byte("working")) {
		t.Fatal("snapshot")
	}
	if status, _ := f.send("GET", "/v1/chat?id=chat", res.Token, ""); status != 200 {
		t.Fatal("chat")
	}
	if status, _ := f.send("GET", "/v1/chat?id=hidden", res.Token, ""); status != 404 {
		t.Fatal("hidden")
	}
	if status, _ := f.send("POST", "/v1/chat?id=chat", res.Token, ""); status != 404 {
		t.Fatal("write route")
	}
	id := f.View().Devices[0].ID
	if err = f.Revoke(id, false); err != nil {
		t.Fatal(err)
	}
	if status, _ := f.send("GET", "/v1/snapshot", res.Token, ""); status != 401 {
		t.Fatal("still authorized")
	}
	if v := f.View(); len(v.Devices) != 1 || v.Devices[0].Trusted || v.Devices[0].Online || v.Address.IsValid() {
		t.Fatal("revoke did not stop idle listener")
	}
	if err = f.Revoke(id, true); err != nil || len(f.View().Devices) != 0 {
		t.Fatal("delete")
	}
}
func TestMobileLANTemporaryLogoutAndDenial(t *testing.T) {
	f := testService(t)
	res := f.pair(t, true, false)
	p, err := load(f.path)
	if err != nil || p.Devices[0].session != "" || p.Devices[0].Trust != "" {
		t.Fatal("temporary authorization persisted")
	}
	if status, _ := f.send("POST", "/v1/disconnect", res.Token, ""); status != 200 {
		t.Fatal("logout", status)
	}
	if status, _ := f.send("POST", "/v1/ping", res.Token, ""); status != 401 {
		t.Fatal("logout ineffective")
	}
	denied := testService(t)
	denied.pair(t, false, true)
	if len(denied.View().Devices) > 0 {
		t.Fatal("rejected device registered")
	}
}
func TestMobileLANExpiryAndAttemptLimit(t *testing.T) {
	f := testService(t)
	if status, _ := f.send("POST", "/v1/pair", "", `{"code":"wrong","name":"Phone","check":"23"}`); status != 400 {
		t.Fatal(status)
	}
	for i := range 9 {
		status, _ := f.send("POST", "/v1/pair", "", `{"code":"wrong","name":"Phone","check":"004180"}`)
		if (i < 8 && status != 403) || (i == 8 && status != 429) {
			t.Fatal(i, status)
		}
	}
	if f.View().Code != "" {
		t.Fatal("too many attempts still active")
	}
	g := testService(t)
	g.mu.Lock()
	g.until = time.Now().Add(-time.Second)
	g.reconcileLocked()
	g.mu.Unlock()
	if g.View().Code != "" || g.View().Address.IsValid() {
		t.Fatal("expired offer")
	}
}
