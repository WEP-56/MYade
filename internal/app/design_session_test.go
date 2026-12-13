package app

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"myade/internal/agenthost"
	"myade/internal/data"
	"myade/internal/myademcp"
)

func TestDesignNavigation(t *testing.T) {
	v := extensionTestUI(t)
	v.Resize(960, 760)
	a, d := v.app, v.app.designs
	const draft = "尚未发送的一句话"
	a.draft.Set(draft)
	first := a.activeProjectID()
	p, err := a.importProject("第二项目", t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	v.Frame()
	v.click(t, "设计")
	if !d.visible || d.host != nil || d.project.Peek() != first || len(v.OpenedURLs()) != 0 {
		t.Fatal("headless UI must not launch a browser or server")
	}
	v.visible(t, "MCP 未启用", true)
	v.click(t, "选择工作区")
	v.click(t, "选择：第二项目")
	if d.project.Peek() != p.ID || a.activeProjectID() != first || a.draft.Peek() != draft {
		t.Fatal("design picker retargeted a chat draft")
	}
	v.click(t, "设置设计 MCP")
	v.capture(t, "design-mcp-opt-in")
	v.click(t, "取消设置设计 MCP")
	if d.enabled.Peek()[p.ID] {
		t.Fatal("cancel enabled design")
	}
	v.click(t, "设置设计 MCP")
	v.click(t, "确认启用设计 MCP")
	if !d.enabled.Peek()[p.ID] || d.enabled.Peek()[first] || a.builtInMCPEnabled() {
		t.Fatal("design opt-in was not independent")
	}
	v.visible(t, "MCP 待连接", true)
	v.click(t, "返回对话")
	if d.visible || a.libraryOpen() || a.draft.Peek() != draft {
		t.Fatal("lost draft")
	}
	v.click(t, "MCP")
	extensionWait(t, v, "subagent")
	v.click(t, "启用设计 MCP")
	v.click(t, "确认启用设计 MCP")
	if !d.enabled.Peek()[first] {
		t.Fatal("missing MCP opt-in from extensions")
	}
	v.click(t, "停用设计 MCP")
	v.click(t, "确认停用设计 MCP")
	if d.enabled.Peek()[first] || !d.enabled.Peek()[p.ID] {
		t.Fatal("wrong project revoked")
	}
	v.click(t, "打开设计")
	if d.project.Peek() != first {
		t.Fatal("MCP entry opened a different workspace")
	}
	v.click(t, "Skills")
	v.click(t, "设计")
	v.Key(ui.Ctrl, ui.KeyN)
	v.Frame()
	if d.visible || a.libraryOpen() {
		t.Fatal("Ctrl+N did not return to composer")
	}
	a.post(func() { a.removeProject(p.ID) })
	v.Frame()
	if d.enabled.Peek()[p.ID] {
		t.Fatal("removed workspace retained design permission")
	}
	v.Frame()
}

func TestDesignReferences(t *testing.T) {
	v := extensionTestUI(t)
	a, d := v.app, v.app.designs
	a.draft.Set("保留内容")
	a.draftCanvas = []data.CanvasItem{{ID: "old-sketch"}}
	a.post(func() { a.activatePreview("../outside.vetd") })
	v.Frame()
	if a.libraryOpen() {
		t.Fatal("outside design link was accepted")
	}
	a.post(func() { a.activatePreview("画板%20v1.vetd/") })
	v.Frame()
	path := filepath.Join(v.root, "画板 v1.vetd")
	if !d.visible || d.pending != path || !a.workspaceOpen.Peek() || a.libraryOpen() || a.panelProject().activeTab.Peek() != "design" {
		t.Fatal("design URL went to ordinary file panel")
	}
	if err := os.Mkdir(path, 0700); err != nil {
		t.Fatal(err)
	}
	manifest := filepath.Join(path, "design.json")
	if err := os.WriteFile(manifest, []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := d.attach(filepath.Join(t.TempDir(), "other.vetd"), "bad"); err == nil {
		t.Fatal("out-of-project reference")
	}
	var attachErr error
	a.post(func() { attachErr = d.attach(path, "选区：#headline") })
	v.Frame()
	if err := attachErr; err != nil {
		t.Fatal(err)
	}
	v.Frame()
	if !d.visible || a.draft.Peek() != "保留内容\n选区：#headline" || len(a.attachments) != 1 || a.attachments[0].Kind != "reference" || a.attachments[0].Path != manifest || len(v.host.starts) != 0 {
		t.Fatal("selection must only extend the draft and reference the manifest")
	}
	if len(a.canvasItems()) != 1 || a.canvasItems()[0].ID != "old-sketch" {
		t.Fatal("legacy chat canvas changed")
	}
	a.toggleWorkspace()
	v.Frame()
	if err := d.attach(path, "bad"); err == nil {
		t.Fatal("background change to draft")
	}
	a.post(func() { a.activatePreview("画板.vetdz") })
	v.Frame()
	if !d.visible || d.pending != filepath.Join(v.root, "画板.vetdz") {
		t.Fatal("share package not routed")
	}
	v.Advance(300 * time.Millisecond)
	v.click(t, "关闭设计画布")
	if d.pending != "" || d.visible {
		t.Fatal("explicit close did not discard pending package")
	}
	a.post(func() { a.activatePreview("画板%20v1.vetd/design.json") })
	v.Frame()
	if d.visible || !a.workspaceOpen.Peek() || a.panelProject().selected.Peek() != "画板 v1.vetd/design.json" {
		t.Fatal("an individual design source file is still an ordinary file")
	}
}

func TestDesignCrossWorkspaceDraft(t *testing.T) {
	v := extensionTestUI(t)
	a, d := v.app, v.app.designs
	first := a.activeProjectID()
	a.draft.Set("first project draft")
	root := t.TempDir()
	second, err := a.importProject("另一个工作区", root)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, "card.vetd")
	if err := os.Mkdir(path, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(path, "design.json"), []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	v.Frame()
	v.click(t, "设计")
	v.click(t, "选择工作区")
	v.click(t, "选择：另一个工作区")
	a.post(func() { err = d.attach(path, "#card") })
	v.Frame()
	if err != nil || a.activeProjectID() != second.ID || a.draft.Peek() != "#card" || len(a.attachments) != 1 || len(v.host.starts) != 0 {
		t.Fatalf("wrong destination for cross-project selection: %v", err)
	}
	a.post(func() { a.startNewSession(first) })
	v.Frame()
	if a.draft.Peek() != "first project draft" || len(a.attachments) != 0 {
		t.Fatal("design leaked into another project's draft")
	}
}

func TestDesignPersistenceNoAutoStart(t *testing.T) {
	store := filepath.Join(t.TempDir(), "sessions.json")
	desktop := func() *App {
		a := New()
		a.bindHost(agenthost.NewHost())
		if err := a.attachLocal(store); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if err := a.Close(); err != nil {
				t.Error(err)
			}
		})
		return a
	}
	a := desktop()
	p, err := a.importProject("project", t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err = a.designs.setEnabled(p.ID, true); err != nil {
		t.Fatal(err)
	}
	if err = a.Close(); err != nil {
		t.Fatal(err)
	}
	b := desktop()
	if !b.designs.enabled.Peek()[p.ID] || b.designs.host != nil || b.designs.view.Peek() != nil || b.builtInMCPEnabled() {
		t.Fatal("must restore choice but not start renderer")
	}
	if err = b.designs.setEnabled(p.ID, false); err != nil {
		t.Fatal(err)
	}
	if err = b.Close(); err != nil {
		t.Fatal(err)
	}
	c := desktop()
	if len(c.designs.enabled.Peek()) != 0 {
		t.Fatal("removed grants persisted")
	}
}

func TestDesignPageIsolation(t *testing.T) {
	o := designOptions().Page
	if o.Session == nil || !o.Session.IsEphemeral() || o.Session == browserOptions().Page.Session || o.Session == designOptions().Page.Session || !o.Untrusted || len(o.TrustedOrigins) > 0 || o.PreloadScript != "" || o.DevTools != mygo.DevToolsDisabled {
		t.Fatal("designer must have a dedicated, untrusted origin and no native IPC")
	}
	const entry = "http://127.0.0.1:12345/PATH/?locale=zh-CN&theme=dark"
	for _, bad := range []string{"about:blank", "file:///tmp/other", "https://example.org", entry + "/rpc", entry + "&x=1", strings.Replace(entry, "12345", "54321", 1)} {
		if designDestination(entry, bad) {
			t.Errorf("allowed %q", bad)
		}
	}
	if !designDestination(entry, entry) || !designDestination(entry, entry+"#frame") {
		t.Fatal("blocked local design shell")
	}
}

type designTestConnector struct {
	*liveTestHost
	renderer agenthost.DesignMCP
}

func (h *designTestConnector) SetDesignMCP(d agenthost.DesignMCP) {
	h.renderer = d
	h.Host.SetDesignMCP(d)
}

// Simulate only the WebView's JS half. Use the real loopback dispatcher,
// original UI event loop and fake model running in an ordinary chat.
func TestDesignChatBridge(t *testing.T) {
	v := extensionTestUI(t)
	a, d := v.app, v.app.designs
	agent := &designTestConnector{liveTestHost: v.host}
	a.bindHost(agent)
	v.click(t, "展开右侧面板")
	v.click(t, "打开 设计画布")
	extensionWait(t, v, "创建设计工程？")
	if err := d.start(d.roots()); err != nil {
		t.Fatal(err)
	}
	base := d.host.URL()
	u, err := url.Parse(base)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
	defer cancel()
	rpc := func(method string, args any) json.RawMessage {
		t.Helper()
		b, err := json.Marshal(map[string]any{"method": method, "args": args})
		if err != nil {
			t.Fatal(err)
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"rpc", bytes.NewReader(b))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", u.Scheme+"://"+u.Host)
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		var result struct {
			Result json.RawMessage
			Error  string
		}
		if err = json.NewDecoder(res.Body).Decode(&result); err != nil || result.Error != "" {
			t.Fatalf("%s: %s (%v)", method, result.Error, err)
		}
		return result.Result
	}
	rpc("tools.register", []any{map[string]any{"name": "vetd_status", "description": "fixture", "inputSchema": map[string]any{"type": "object"}}})
	v.click(t, "确认创建设计工程")
	var create struct{ ID, Name, Cwd string }
	if err := json.Unmarshal(rpc("tools.next", nil), &create); err != nil || create.ID == "" || create.Name != "$new" || !sameDesignPath(create.Cwd, v.root) {
		t.Fatalf("creation dispatch: %+v %v", create, err)
	}
	if agent.renderer != nil || d.enabled.Peek()[a.activeProjectID()] {
		t.Fatal("granted before creation completed")
	}
	path := filepath.Join(v.root, "site.vetd")
	if err = os.Mkdir(path, 0700); err != nil {
		t.Fatal(err)
	}
	rpc("active", map[string]string{"path": path, "cwd": v.root, "toolId": create.ID})
	rpc("tools.resolve", map[string]any{"id": create.ID, "result": map[string]string{"path": path, "cwd": v.root}})
	extensionWait(t, v, "MCP 已就绪")
	if !sameDesignPath(d.path.Peek(), path) || agent.renderer == nil || len(agent.renderer.DesignTools(v.root)) != 1 || agent.renderer.DesignBinding(t.TempDir()) != "" {
		t.Fatal("selected design not scoped to opted-in project")
	}
	bound := agent.renderer.DesignBinding(v.root)
	for _, step := range []struct{ label, surface string }{{"大屏查看设计", "gallery"}, {"在右侧编辑", "dock"}} {
		v.click(t, step.label)
		var event struct {
			Name      string
			Arguments struct{ Surface string }
		}
		if err := json.Unmarshal(rpc("tools.next", nil), &event); err != nil || event.Name != "$surface" || event.Arguments.Surface != step.surface || agent.renderer.DesignBinding(v.root) != bound || d.host.URL() != base {
			t.Fatalf("surface transition: %+v %v", event, err)
		}
	}
	v.Advance(300 * time.Millisecond)
	v.click(t, "收起工作区")
	if d.idle == nil || d.host == nil {
		t.Fatal("folding must hide, not close, the page")
	}
	run := v.send(t, "Describe this design")
	if d.idle != nil || d.visible {
		t.Fatal("active turn should keep hidden renderer alive")
	}
	if data := rpc("tools.next", nil); !bytes.Contains(data, []byte(`"running":true`)) {
		t.Fatalf("no start event: %s", data)
	}
	renderer := agent.renderer
	binding := myademcp.WithDesignBinding(ctx, renderer.DesignBinding(v.root))
	result := make(chan error, 1)
	go func() {
		reply, err := renderer.CallDesignTool(binding, v.root, "vetd_status", json.RawMessage("{}"))
		if err == nil && !bytes.Contains(reply, []byte("site.vetd")) {
			err = fmt.Errorf("missing reply: %s", reply)
		}
		result <- err
	}()
	var call struct{ ID, Name string }
	if err = json.Unmarshal(rpc("tools.next", nil), &call); err != nil || call.ID == "" || call.Name != "vetd_status" {
		t.Fatalf("bad dispatch: %+v %v", call, err)
	}
	rpc("tools.resolve", map[string]any{"id": call.ID, "result": map[string]string{"design": "site.vetd"}})
	if err = <-result; err != nil {
		t.Fatal(err)
	}
	run.finish(nil)
	v.Frame()
	if data := rpc("tools.next", nil); !bytes.Contains(data, []byte(`"running":false`)) {
		t.Fatalf("no end event: %s", data)
	}
	if d.idle == nil {
		t.Fatal("idle lease not renewed")
	}
	v.click(t, "设计")
	if d.host == nil || d.idle != nil || d.host.URL() != base || !sameDesignPath(d.host.Active(), path) {
		t.Fatal("lost live renderer")
	}
	v.click(t, "关闭设计面板")
	if d.host != nil || agent.renderer != nil || d.idle != nil || renderer.DesignBinding(v.root) != "" {
		t.Fatal("renderer not revoked")
	}
}

func TestDesignDockCancelAndReuse(t *testing.T) {
	v := extensionTestUI(t)
	v.Resize(960, 700)
	a, d := v.app, v.app.designs
	a.draft.Set("not sent")
	v.click(t, "展开右侧面板")
	v.Advance(300 * time.Millisecond)
	v.click(t, "打开 设计画布")
	extensionWait(t, v, "创建设计工程？")
	v.capture(t, "design-dock-create")
	v.click(t, "取消创建设计工程")
	if project, _, err := dockBundles(v.root); err != nil || project != "" || a.libraryOpen() || !d.visible || d.enabled.Peek()[a.activeProjectID()] || a.draft.Peek() != "not sent" || len(v.host.starts) > 0 {
		t.Fatal("cancel changed a design, grant or draft")
	}
	v.click(t, "关闭设计画布")
	path := filepath.Join(v.root, "已有.vetd")
	if err := os.Mkdir(path, 0700); err != nil {
		t.Fatal(err)
	}
	v.Advance(260 * time.Millisecond)
	v.click(t, "打开 设计画布")
	deadline := time.Now().Add(3 * time.Second)
	for d.pending == "" && time.Now().Before(deadline) {
		v.Frame()
	}
	if d.pending != path || d.createPrompt.Peek() != "" || d.enabled.Peek()[a.activeProjectID()] || d.surface != "dock" {
		t.Fatal("should offer existing bundle without creation or new grant")
	}
	if err := os.Mkdir(filepath.Join(v.root, "more.vetd"), 0700); err != nil {
		t.Fatal(err)
	}
	if path, multiple, err := dockBundles(v.root); err != nil || path != "" || !multiple {
		t.Fatal("must not choose one of several designs")
	}
	v.click(t, "大屏查看设计")
	if d.surface != "gallery" || a.extensionTab.Peek() != designTab {
		t.Fatal("dock didn't expand")
	}
	v.click(t, "在右侧编辑")
	if d.surface != "dock" || a.draft.Peek() != "not sent" || a.libraryOpen() {
		t.Fatal("did not return to same draft")
	}
}

func TestDesignDockPreservesSketch(t *testing.T) {
	v := extensionTestUI(t)
	a := v.app
	a.draftCanvas = []data.CanvasItem{{ID: "old", Title: "保留旧草图"}}
	v.click(t, "展开右侧面板")
	v.click(t, "打开 设计画布")
	extensionWait(t, v, "创建设计工程？")
	v.click(t, "取消创建设计工程")
	v.click(t, "打开旧版会话草图")
	v.Advance(250 * time.Millisecond)
	v.visible(t, "保留旧草图", true)
	if a.designs.visible || a.panelProject().activeTab.Peek() != "sketch" {
		t.Fatal("competing editors")
	}
	v.click(t, "设计画布")
	if !a.designs.visible || len(a.canvasItems()) != 1 {
		t.Fatal("lost earlier sketch")
	}
}
