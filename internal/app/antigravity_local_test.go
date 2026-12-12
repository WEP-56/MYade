package app

import (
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

	"github.com/egoist/mygo/ui"
	"myade/internal/agent"
	"myade/internal/data"
)

// Exercise the actual UI -> Host -> agy path without sending the project or a
// prompt to a remote model. The HTTP fixture checks what agy got back.
func TestAntigravityDesktopLocal(t *testing.T) {
	if os.Getenv("MYADE_SMOKE_PROVIDER") != agent.Antigravity {
		t.Skip("set MYADE_SMOKE_PROVIDER to antigravity")
	}
	exe, err := agent.Resolve(agent.Antigravity)
	if err != nil {
		t.Fatal(err)
	}
	home := t.TempDir()
	settings := filepath.Join(home, ".gemini", "antigravity-cli")
	if err := os.MkdirAll(settings, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(settings, "settings.json"), []byte(`{"modelProvider":"gemini"}`), 0600); err != nil {
		t.Fatal(err)
	}
	var calls atomic.Int32
	var answered, retained, handedOff, resumed atomic.Bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct{ Contents, Tools []json.RawMessage }
		if json.NewDecoder(r.Body).Decode(&req) != nil || len(req.Contents) == 0 {
			http.Error(w, "bad body", 400)
			return
		}
		part := `{"text":"ok"}`
		if len(req.Tools) > 0 {
			switch calls.Add(1) {
			case 1:
				part = `{"functionCall":{"name":"ask_question","args":{"questions":[{"question":"选择颜色","options":["蓝色","绿色"]},{"question":"选择内容","is_multi_select":true,"options":["A, B","C"]}]}}}`
			case 2:
				answer := string(req.Contents[len(req.Contents)-1])
				answered.Store(strings.Contains(answer, "绿色") && strings.Contains(answer, "A, B") && strings.Contains(answer, "补充"))
				part = `{"text":"收到完整回答"}`
			case 3:
				part = `{"functionCall":{"name":"run_command","args":{"CommandLine":"echo myade","toolSummary":"echo","WaitMsBeforeAsync":1000}}}`
			case 5:
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(503)
				fmt.Fprint(w, `{"error":{"code":503,"message":"model unavailable","status":"UNAVAILABLE"}}`)
				return
			case 7:
				prompt := string(req.Contents[len(req.Contents)-1])
				handedOff.Store(strings.Contains(prompt, "源会话需求") && strings.Contains(prompt, "交接前的结果") && strings.Contains(prompt, "接手验证"))
				part = `{"text":"交接确认"}`
			case 8:
				prompt := string(req.Contents[len(req.Contents)-1])
				resumed.Store(strings.Contains(prompt, "交接前的结果") && strings.Contains(prompt, "交接确认") && strings.Contains(prompt, "重启续聊"))
				part = `{"text":"恢复确认"}`
			default:
				for _, item := range req.Contents {
					if strings.Contains(string(item), "收到完整回答") {
						retained.Store(true)
					}
				}
				part = `{"text":"继续成功"}`
			}
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprintf(w, "data: "+`{"candidates":[{"content":{"role":"model","parts":[%s]},"finishReason":"STOP"}],"usageMetadata":{"totalTokenCount":30,"promptTokenCount":25,"candidatesTokenCount":5}}`+"\n\n", part)
	}))
	t.Cleanup(server.Close)
	for key, value := range map[string]string{"MYADE_AGY_PATH": exe, "MYADE_MCP_SERVERS": "", "HOME": home, "USERPROFILE": home, "GOOGLE_GEMINI_BASE_URL": server.URL, "GEMINI_API_KEY": "local-fixture"} {
		t.Setenv(key, value)
	}
	v := newLiveTestUI(t, t.TempDir())
	v.app.host = v.host.Host
	wait := func(predicate func() bool) {
		t.Helper()
		deadline := time.Now().Add(25 * time.Second)
		tick := time.NewTicker(12 * time.Millisecond)
		defer tick.Stop()
		for !predicate() {
			if time.Now().After(deadline) {
				t.Fatalf("timed out after %d requests, UI %q", calls.Load(), v.Texts())
			}
			<-tick.C
			v.Frame()
		}
	}
	send := func(text string) {
		t.Helper()
		if err := v.Focus("会话内容"); err != nil {
			t.Fatal(err)
		}
		v.Type(text)
		v.Key(0, ui.KeyEnter)
		v.Frame()
		if v.app.runningTurn() == nil {
			t.Fatal("turn did not start")
		}
	}
	v.app.changeDraftAgent(agent.Antigravity)
	wait(func() bool { return !v.app.probes[agent.Antigravity].loading })
	if v.app.probes[agent.Antigravity].catalog == nil {
		t.Fatal("no model catalog")
	}
	v.click(t, "选择权限")
	v.click(t, "先规划")
	send("提问")
	wait(func() bool { return v.HasText("绿色") })
	v.capture(t, "agy-real-single")
	v.click(t, "绿色")
	wait(func() bool { return v.HasText("A, B") })
	v.click(t, "A, B")
	if err := v.Focus("回答 Agent"); err != nil {
		t.Fatal(err)
	}
	v.Type("补充")
	v.Frame()
	v.capture(t, "agy-real-multi")
	v.click(t, "提交回答")
	wait(func() bool { return v.app.runningTurn() == nil })
	v.visible(t, "收到完整回答", true)
	if !answered.Load() {
		t.Fatal("model did not get selected and custom answers")
	}
	id := v.app.activeConv.Peek()
	if v.app.usage[id].Total == 0 || len(v.app.catalogs[id].Commands) == 0 {
		t.Fatal("missing usage or commands")
	}
	v.click(t, "选择权限")
	v.click(t, "请求批准")
	send("请求执行")
	wait(func() bool { return v.HasText("允许一次") })
	v.capture(t, "agy-real-approval")
	v.click(t, "停止本轮")
	wait(func() bool { return v.app.runningTurn() == nil })
	v.visible(t, "请求已失效", true)
	v.visible(t, "允许一次", false)
	send("继续")
	wait(func() bool { return v.app.runningTurn() == nil })
	v.visible(t, "继续成功", true)
	c := v.app.activeConversation()
	if c.ID != id || !retained.Load() || len(c.Messages) != 3 || c.Messages[1].Turn.State != data.TurnStopped || c.Messages[2].Turn.State != data.TurnDone {
		t.Fatal("wrong continuation")
	}
	send("模拟服务不可用")
	wait(func() bool {
		for _, text := range v.Texts() {
			if strings.Contains(text, "HTTP 503") && strings.Contains(text, "第 1 次重试") {
				return true
			}
		}
		return false
	})
	v.visible(t, "等待模型响应…", false)
	v.capture(t, "agy-real-retry")
	v.click(t, "停止本轮")
	wait(func() bool { return v.app.runningTurn() == nil })
	if calls.Load() != 5 || v.app.activeConversation().Messages[3].Turn.State != data.TurnStopped {
		t.Fatal("retry was not stopped during backoff")
	}
	send("重试停止后继续")
	wait(func() bool { return v.app.runningTurn() == nil })
	if calls.Load() != 6 || v.app.activeConversation().Messages[4].Turn.State != data.TurnDone {
		t.Fatal("unexpected retry after cancellation")
	}
	if len(v.Untracked()) != 0 || len(v.StaticEffects()) != 0 {
		t.Fatal(v.Untracked(), v.StaticEffects())
	}
	// A local source fixture hands off to the real agy process. Check the
	// actual request body at the loopback model endpoint.
	v = newLiveTestUI(t, t.TempDir())
	source := v.send(t, "源会话需求")
	source.sink(agent.Event{Text: "交接前的结果"})
	source.finish(nil)
	v.Frame()
	v.app.host = v.host.Host
	v.app.chooseAgent(agent.Antigravity)
	wait(func() bool { return !v.app.modelProbe().loading })
	send("接手验证")
	wait(func() bool { return v.app.runningTurn() == nil })
	v.visible(t, "交接确认", true)
	if !handedOff.Load() || v.app.activeConv.Peek() != source.id || v.app.activeConversation().AgentID != agent.Antigravity {
		t.Fatal("handoff did not reach agy with the original conversation context")
	}
	if len(v.Untracked()) != 0 || len(v.StaticEffects()) != 0 {
		t.Fatal(v.Untracked(), v.StaticEffects())
	}
	root := v.root
	if err := v.app.Close(); err != nil {
		t.Fatal(err)
	}
	v = newLiveTestUI(t, root)
	v.app.host = v.host.Host
	v.click(t, "会话：源会话需求")
	send("重启续聊")
	wait(func() bool { return v.app.runningTurn() == nil })
	v.visible(t, "恢复确认", true)
	if !resumed.Load() || v.app.activeConv.Peek() != source.id {
		t.Fatal("history did not reach fresh agy process")
	}
}
