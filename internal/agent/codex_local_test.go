package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestCodexLocalQuestions(t *testing.T) {
	if os.Getenv("MYADE_SMOKE_PROVIDER") != Codex {
		t.Skip("set MYADE_SMOKE_PROVIDER to codex")
	}
	var calls atomic.Int32
	steered := make(chan error, 1)
	var sawAnswer atomic.Bool
	h := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/responses" {
			http.NotFound(w, r)
			return
		}
		n := calls.Add(1)
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprintf(w, "event: response.created\ndata: {\"type\":\"response.created\",\"response\":{\"id\":\"resp-%d\"}}\n\n", n)
		if n == 1 {
			fmt.Fprint(w, `event: response.output_item.done
data: {"type":"response.output_item.done","item":{"type":"function_call","name":"request_user_input_async","call_id":"call1","arguments":"{\"questions\":[{\"title\":\"显示正常吗？\",\"options\":[\"正常\",\"异常\"]}]}"}}

`)
		} else {
			var body struct {
				Input []struct {
					CallID  string `json:"call_id"`
					Output  string
					Content json.RawMessage
				}
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Error(err)
			}
			var accepted bool
			for _, item := range body.Input {
				if strings.Contains(string(item.Content), "测试回答") {
					sawAnswer.Store(true)
				}
				if item.CallID == "call1" && item.Output == `{"accepted":true}` {
					accepted = true
				}
			}
			if n == 2 {
				if !accepted {
					t.Error("missing accepted async question")
				}
				select {
				case err := <-steered:
					if err != nil {
						t.Error(err)
					}
				case <-time.After(3 * time.Second):
					t.Error("missing steer")
				}
			}
			fmt.Fprint(w, `event: response.output_item.done
data: {"type":"response.output_item.done","item":{"type":"message","id":"msg-final","role":"assistant","content":[{"type":"output_text","text":"done"}]}}

`)
		}
		fmt.Fprintf(w, "event: response.completed\ndata: {\"type\":\"response.completed\",\"response\":{\"id\":\"resp-%d\",\"usage\":{\"input_tokens\":0,\"output_tokens\":0,\"total_tokens\":0}}}\n\n", n)
	}))
	defer h.Close()
	dir := t.TempDir()
	config := fmt.Sprintf(`model = "gpt-6.3-astra"
model_provider = "mock_provider"
[model_providers.mock_provider]
name = "Local"
base_url = "%s/v1"
wire_api = "responses"
request_max_retries = 0
stream_max_retries = 0
`, h.URL)
	if err := os.WriteFile(filepath.Join(dir, "config.toml"), []byte(config), 0600); err != nil {
		t.Fatal(err)
	}
	exe, err := Resolve(Codex)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	s, err := (codexDriver{}).Open(ctx, Config{Executable: exe, Cwd: dir, env: map[string]string{"CODEX_HOME": dir}})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	var text string
	var cards []*Approval
	err = s.Prompt(ctx, "ask", func(e Event) {
		text += e.Text
		if e.Approval != nil {
			cards = append(cards, e.Approval)
			send := s.(SteerableSession).PrepareSteer("测试回答")
			go func() { steered <- send() }()
		}
	})
	if err != nil || !strings.HasSuffix(text, "done") || len(cards) != 1 || cards[0].Title != "显示正常吗？" || len(cards[0].Options) != 2 || cards[0].FollowUp == "" || !sawAnswer.Load() {
		t.Fatalf("text %q, cards %v, calls %d, sawAnswer %t: %v", text, cards, calls.Load(), sawAnswer.Load(), err)
	}
}
