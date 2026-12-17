package app

import (
	"net"
	"net/url"
	"strconv"
	"strings"
	"unicode"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// browserAddress is used for typed input only. Page requests and links must
// already be absolute web URLs: never let the framework resolve a path in
// the application's own frontend.
func browserAddress(raw string) string {
	raw = strings.TrimSpace(raw)
	if prefix, _, ok := strings.Cut(raw, "://"); ok && !strings.ContainsAny(prefix, "/?#") {
		return webAddress(raw)
	}
	u, err := url.Parse("//" + raw)
	if err != nil || u.Hostname() == "" {
		return ""
	}
	host := strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
	ip := net.ParseIP(host)
	switch {
	case host == "localhost", strings.HasSuffix(host, ".localhost"), strings.HasSuffix(host, ".test"),
		ip.IsLoopback(), ip.IsUnspecified(), ip.IsPrivate():
		return webAddress("http://" + raw)
	case strings.Contains(host, "."), ip != nil:
		return webAddress("https://" + raw)
	}
	return ""
}

func webAddress(raw string) string {
	if strings.Contains(raw, "\\") || strings.IndexFunc(raw, func(r rune) bool {
		return unicode.IsSpace(r) || unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r)
	}) >= 0 {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Hostname() == "" ||
		u.User != nil || strings.HasSuffix(u.Host, ":") {
		return ""
	}
	if port := u.Port(); port != "" {
		n, err := strconv.Atoi(port)
		if err != nil || n < 1 || n > 65535 {
			return ""
		}
	}
	return u.String()
}

// One private page per workspace. The element can unmount when tabs or
// projects change; its page and native navigation history stay alive until
// the browser tab is explicitly closed.
type browserState struct {
	openTab                 func(string)
	view                    *ui.Signal[*mygo.WebView]
	current, input, failure *ui.Signal[string]
	loading, back, forward  *ui.Signal[bool]
}

func newBrowserState() *browserState {
	return &browserState{
		view:    ui.NewSignal[*mygo.WebView](nil),
		current: ui.NewSignal(""),
		input:   ui.NewSignal(""),
		failure: ui.NewSignal(""),
		loading: ui.NewSignal(false),
		back:    ui.NewSignal(false),
		forward: ui.NewSignal(false),
	}
}

func (p *panelProjectState) closeBrowser() {
	b := p.browser
	if v := b.view.Peek(); v != nil {
		b.view.Set(nil)
		if !v.IsDestroyed() {
			v.Destroy()
		}
	}
	p.browser = newBrowserState()
}

func browserOptions() mygo.WebViewOptions {
	return mygo.WebViewOptions{
		Page: mygo.PageOptions{
			Untrusted: true, Session: mygo.NewEphemeralSession(), DevTools: mygo.DevToolsDisabled,
			SwipeNavigation: true, PinchZoom: true,
		},
	}
}

func (b *browserState) fail(message string) {
	b.loading.Set(false)
	b.failure.Set(message)
}

func (b *browserState) begin() {
	b.failure.Set("")
	b.loading.Set(true)
}

func (b *browserState) syncPage(page *mygo.Page, address string) {
	if dest := webAddress(address); dest != "" && dest != b.current.Peek() {
		// A redirect may finish while a different address is being typed.
		if b.input.Peek() == b.current.Peek() {
			b.input.Set(dest)
		}
		b.current.Set(dest)
	}
	b.back.Set(page.CanGoBack())
	b.forward.Set(page.CanGoForward())
}

func (b *browserState) navigate(win *mygo.Window, address string) {
	dest := webAddress(address)
	if dest == "" {
		return
	}
	b.input.Set(dest)
	b.current.Set(dest)
	b.begin()
	view := b.view.Peek()
	if view == nil {
		const unavailable = "内嵌浏览器不可用。请检查系统网页组件，或用外部浏览器打开。"
		if win == nil {
			b.fail(unavailable)
			return
		}
		var err error
		view, err = win.NewWebView(browserOptions())
		if err != nil {
			b.fail(unavailable)
			return
		}
		// Install all handlers before the first request, including redirects.
		b.bindPage(win, view)
		b.view.Set(view)
	}
	if err := view.Page().LoadURL(dest); err != nil {
		b.fail("无法打开此地址。请检查网址后重试。")
	}
}

func (b *browserState) bindPage(win *mygo.Window, view *mygo.WebView) {
	page := view.Page()
	page.OnPageTitleUpdated(func(e *mygo.TitleEvent) { e.PreventDefault() })
	page.OnWillNavigate(func(e *mygo.NavigateEvent) {
		if webAddress(e.URL) == "" {
			e.PreventDefault()
			b.loading.Set(false)
			return
		}
		b.begin()
	})
	page.OnDidNavigate(func(address string) {
		b.syncPage(page, address)
	})
	page.OnDidFinishLoad(func() {
		b.syncPage(page, page.URL())
		b.loading.Set(false)
	})
	page.OnDidFailLoad(func(e *mygo.LoadError) {
		b.syncPage(page, e.URL)
		b.fail("请检查网址和网络，或确认本地开发服务器已启动。")
	})
	page.OnRenderProcessGone(func(string) {
		b.fail("网页进程已退出，请重试。")
	})
	// Never create a new app window for web content. Adopt a deliberate
	// target=_blank click into another isolated workspace tab.
	page.SetWindowOpenHandler(func(req mygo.WindowOpenRequest) *mygo.WindowOptions {
		if req.UserInitiated && webAddress(req.URL) != "" {
			win.Update(func() {
				if b.view.Peek() == view && !view.IsDestroyed() {
					if b.openTab != nil {
						b.openTab(req.URL)
					}
				}
			})
		}
		return nil
	})
}

func (b *browserState) reload(win *mygo.Window) {
	if v := b.view.Peek(); v != nil && b.failure.Peek() == "" {
		b.begin()
		v.Page().Reload()
	} else {
		b.navigate(win, b.current.Peek())
	}
}
