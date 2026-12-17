package agent

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

// Exercise the real adapter, including its SSE reader and prompt receipt. The
// failed step is not another successful call in the recorded usage ledger.
func TestOpenCodeFailedStepSnapshot(t *testing.T) {
	var prompts atomic.Int32
	h := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/event":
			w.Header().Set("Content-Type", "text/event-stream")
			for _, event := range []string{
				`{"type":"session.step.ended","id":"ok","data":{"sessionID":"s","tokens":{"input":60,"output":10}}}`,
				`{"type":"session.usage.updated","data":{"sessionID":"s","tokens":{"input":900,"output":40}}}`,
				`{"type":"session.step.failed","id":"f","data":{"sessionID":"s","tokens":{"input":120,"output":3,"reasoning":2,"cache":{"read":4,"write":1}},"error":{"type":"provider.content-filter","message":"filtered","response":{"body":"private-sample","headers":{"x":"private-headers"}}}}}`,
				`{"type":"session.step.failed","id":"f","data":{"sessionID":"s","tokens":{"input":120,"output":3,"reasoning":2,"cache":{"read":4,"write":1}}}}`,
				`{"type":"session.step.failed","id":"missing","data":{"sessionID":"s","error":{"type":"provider.content-filter","message":"filtered"}}}`,
				`{"type":"session.execution.failed","data":{"sessionID":"s","error":{"type":"provider.content-filter","message":"filtered","response":{"body":"private-sample"}}}}`,
			} {
				fmt.Fprintf(w, "data: %s\n\n", event)
			}
		case "/session/s/prompt":
			prompts.Add(1)
			fmt.Fprint(w, `{"data":{"id":"m","type":"user","sessionID":"s"}}`)
		default:
			t.Errorf("unexpected request: %s", r.URL.Path)
			w.WriteHeader(404)
		}
	}))
	defer h.Close()
	s := &ocSession{ocServer: &ocServer{client: h.Client(), base: h.URL}, id: "s", path: "/session/s", mode: "build"}
	var updates []Event
	var labels []string
	err := s.Prompt(t.Context(), "test", func(e Event) {
		if e.Usage != nil {
			updates = append(updates, e)
		}
		if e.Status != "" {
			labels = append(labels, e.Status)
		}
	})
	if err == nil || err.Error() != "provider.content-filter · filtered" || strings.Contains(strings.Join(labels, " "), "private-") {
		t.Errorf("unexpected failure: %v / %#v", err, labels)
	}
	if len(updates) != 3 || *updates[2].Usage != (Usage{ContextUsed: 130, Total: 940}) || updates[0].Recorded.Total != 70 || updates[2].Recorded.Total != 0 || len(updates[2].ByModel) != 0 || prompts.Load() != 1 {
		t.Fatalf("usage=%+v prompts=%d", updates, prompts.Load())
	}
}

func TestOpenCodeFailureDetail(t *testing.T) {
	for _, tt := range []struct {
		e    ocError
		want string
	}{
		{ocError{Status: 401, Type: "provider.auth", Message: "rejected"}, "HTTP 401 · rejected"},
		{ocError{Status: 200, Type: "provider.content-filter", Message: "filtered"}, "provider.content-filter · filtered"},
		{ocError{Type: "provider.error", Message: "Bearer private-example"}, "provider.error · Bearer [已隐藏]"},
		{ocError{Type: "provider.error"}, "provider.error"},
		{ocError{Message: "failed"}, "failed"},
		{ocError{Status: 503}, "HTTP 503"},
		{ocError{}, ""},
	} {
		if got := tt.e.detail(); got != tt.want {
			t.Errorf("got %q, want %q", got, tt.want)
		}
	}
}
