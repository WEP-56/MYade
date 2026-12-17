package app

import (
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func TestBrowserAddress(t *testing.T) {
	for raw, want := range map[string]string{
		"localhost:5173/a?to=https://example.org": "http://localhost:5173/a?to=https://example.org",
		" example.org/docs?q=1#part ":             "https://example.org/docs?q=1#part",
		"https://example.org:8443/app":            "https://example.org:8443/app",
		"HTTP://localhost:5173":                   "http://localhost:5173",
		"localhost:5173/":                         "http://localhost:5173/",
		"app.localhost/app":                       "http://app.localhost/app",
		"127.0.0.2:8080/path":                     "http://127.0.0.2:8080/path",
		"0.0.0.0:8000":                            "http://0.0.0.0:8000",
		"[::1]:9000":                              "http://[::1]:9000",
		"https:// localhost":                      "", "javascript:alert(1)": "", "file:///etc/passwd": "",
		"data:text/html,x": "", "https://user@not-example.org": "", "https://user:pw@localhost": "",
		"mailto:hello@example.org": "", "http://:3000/": "", "https://": "", "https://a:99999": "",
		"https://example.org:": "", "https://example.org/a\u202eb": "", "http://a\\b": "", "http://host/a\nb": "",
		"//example.com": "", "/preview": "", "W:\\example\\main.go": "", "not a URL": "", "": "",
	} {
		if got := browserAddress(raw); got != want {
			t.Errorf("browserAddress(%q)=%q; want %q", raw, got, want)
		}
	}
	for _, bad := range []string{"localhost:8080", "/frontend", "mygo://localhost/", "javascript:void(0)", "https://user@host", "about:blank", "file:///tmp/test.html"} {
		if webAddress(bad) != "" {
			t.Errorf("implicit or unsafe page navigation: %q", bad)
		}
	}
	if previewOf("http://u:pass@host/").kind != "" {
		t.Fatal("userinfo in timeline preview")
	}
}

func TestBrowserOptions(t *testing.T) {
	a, b := browserOptions(), browserOptions()
	if a.URL != "" || !a.Page.Untrusted || a.Page.DevTools != mygo.DevToolsDisabled || a.Page.Session == nil || !a.Page.Session.IsEphemeral() || a.Page.Session == b.Page.Session || len(a.Page.TrustedOrigins) != 0 || a.Page.PreloadScript != "" {
		t.Fatal("browser should start blank with an isolated ephemeral page and no application access")
	}
}

func TestBrowserWorkspace(t *testing.T) {
	a := New()
	t.Cleanup(func() { _ = a.Close() })
	v := liveTestUI{Tester: ui.NewTester(a.View, 1440, 900), app: a}
	t.Cleanup(v.Close)
	click := func(label string) { t.Helper(); v.click(t, label); v.Advance(300 * time.Millisecond) }
	click("展开右侧面板")
	click("打开 浏览器")
	v.capture(t, "browser-empty")
	p := a.panelProject()
	b := p.browser
	if !v.HasText("网页预览") {
		t.Fatalf("no empty state: %q", v.Texts())
	}
	v.Key(ui.Cmd, ui.KeyL)
	v.Type("localhost:5173/docs")
	v.Key(0, ui.KeyEnter)
	v.Advance(300 * time.Millisecond)
	const first = "http://localhost:5173/docs"
	if b.current.Peek() != first || !v.HasText("内嵌浏览器不可用") || len(v.OpenedURLs()) != 0 {
		t.Fatalf("expected explicit no-native fallback, current %q, opened %q, UI %q", b.current.Peek(), v.OpenedURLs(), v.Texts())
	}
	v.capture(t, "browser-fallback")
	v.Key(ui.Cmd, ui.KeyL)
	v.Type("javascript:alert(1)")
	v.Key(0, ui.KeyEnter)
	if b.current.Peek() != first || len(v.OpenedURLs()) != 0 {
		t.Fatal("invalid input navigated")
	}
	v.Key(0, ui.KeyEscape)
	if b.input.Peek() != first {
		t.Fatalf("Escape left input %q", b.input.Peek())
	}
	click("复制 URL")
	if v.Clipboard() != first {
		t.Fatalf("unexpected URL copied: %q", v.Clipboard())
	}
	click("在系统浏览器中打开")
	if !slices.Equal(v.OpenedURLs(), []string{first}) {
		t.Fatalf("explicit external opening failed: %v", v.OpenedURLs())
	}
	v.Key(ui.Cmd, ui.KeyL)
	v.Type("example.org")
	v.Key(0, ui.KeyEnter)
	if b.current.Peek() != "https://example.org" {
		t.Fatalf("Ctrl+L did not select previous address: %q", b.current.Peek())
	}
	click("新建标签页")
	click("打开 文件")
	click("浏览器")
	if p.browser != b || b.current.Peek() != "https://example.org" {
		t.Fatal("switching tab reset browser")
	}
	click("收起工作区")
	a.activatePreview("https://example.org/new")
	v.Advance(300 * time.Millisecond)
	id := p.activeTab.Peek()
	next := p.dockPanel(id)
	if !a.workspaceOpen.Peek() || dockKind(id) != "browser" || next == p || next.browser.current.Peek() != "https://example.org/new" || b.current.Peek() != "https://example.org" || len(p.tabs.Peek()) != 3 {
		t.Fatalf("preview did not open a separate browser: %v", p.tabs.Peek())
	}
	a.closeWorkspaceTab(id)
	if b.current.Peek() != "https://example.org" {
		t.Fatal("closing second browser reset first tab")
	}

	a.draftProject.Set("other")
	v.Advance(300 * time.Millisecond)
	if a.panelProject().browser.current.Peek() != "" {
		t.Fatal("other workspace inherited URL")
	}
	a.draftProject.Set("")
	v.Advance(300 * time.Millisecond)
	click("关闭浏览器")
	if p.browser == b || p.browser.current.Peek() != "" {
		t.Fatal("closed browser retained state")
	}
}

func TestBrowserTimelineLinks(t *testing.T) {
	for _, source := range []string{"user", "agent"} {
		t.Run(source, func(t *testing.T) {
			a := NewTimelinePreview()
			t.Cleanup(func() { _ = a.Close() })
			const url = "http://localhost:5173/docs"
			label := url
			if source == "user" {
				a.convs[0].Messages[0].Content = url
			} else {
				a.convs[0].Messages[0].Turn.Entries[2].Text = "[打开本地预览](" + url + ")"
				label = "打开本地预览"
			}
			v := ui.NewTester(a.View, 1440, 900)
			t.Cleanup(v.Close)
			v.Advance(300 * time.Millisecond)
			if source == "agent" {
				openPreviewTurnProcess(t, v)
			}
			r, ok := v.Find(label)
			if !ok {
				t.Fatalf("cannot find link: %q", v.Texts())
			}
			v.ClickAt(ui.Point{X: r.X + 12, Y: r.Y + r.H/2})
			v.Advance(300 * time.Millisecond)
			p := a.panelProject()
			if p.activeTab.Peek() != "browser" || p.browser.current.Peek() != url || len(v.OpenedURLs()) > 0 {
				t.Fatalf("didn't open link in panel; at %+v; UI %q", r, v.Texts())
			}
		})
	}
}
