package app

import (
	"math"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"myade/internal/design"
	"myade/internal/icons"
)

func (a *App) browserTab(t design.Tokens, p *panelProjectState) {
	project := a.panelProject()
	p.browser.openTab = func(url string) {
		if a.panelProject() != project || project.dockPanel(project.activeTab.Peek()) != p || dockKind(project.activeTab.Peek()) != "browser" {
			return
		}
		target := project.dockPanel(a.newDockInstance("browser"))
		target.browser.navigate(a.win, url)
	}

	b := p.browser
	c := ui.Current()
	empty := func() bool { return b.current.Get() == "" }
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0), s.Padding(7), s.Gap(7)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Height(32), s.Gap(2), s.Align(s.Center), s.NoShrink(true)).Children(func() {
			action := func(svg *ui.SVG, label string, disabled func() bool, run func()) {
				iconButton(t, BtnGhost, BtnIconSM, svg, 14, label, label, run).
					Disabled(disabled).Style(s.NoShrink(true), s.When(disabled, s.Opacity(0.35)))
			}
			history := func(svg *ui.SVG, label string, can *ui.Signal[bool], goTo func(*mygo.Page)) {
				action(svg, label, func() bool { return !can.Get() }, func() {
					if v := b.view.Peek(); v != nil && can.Peek() {
						b.begin()
						goTo(v.Page())
					}
				})
			}
			history(icons.ArrowLeft, "后退", b.back, (*mygo.Page).GoBack)
			history(icons.ArrowRight, "前进", b.forward, (*mygo.Page).GoForward)
			reload := func() { b.reload(a.win) }
			ui.Show(b.loading.Get, func() {
				iconButton(t, BtnGhost, BtnIconSM, icons.X, 14, "停止加载", "停止加载", func() {
					if v := b.view.Peek(); v != nil {
						v.Page().Stop()
						b.syncPage(v.Page(), v.Page().URL())
					}
					b.loading.Set(false)
				})
			}, func() {
				action(icons.RefreshCw, "刷新网页", empty, reload)
			})
			input := ui.TextInput(b.input).Placeholder("输入网址或 localhost:端口")
			input.OnSubmit(func() {
				address := browserAddress(b.input.Peek())
				if address == "" {
					a.pushToast("请输入有效的 HTTP 或 HTTPS 网址，不能包含登录信息", "warn")
					return
				}
				b.navigate(a.win, address)
				if view := b.view.Peek(); view != nil {
					view.Focus()
				}
			}).OnTextKey(func(k ui.TextKey) bool {
				if k.Key != ui.KeyEscape || k.Mods != 0 {
					return false
				}
				k.SetText(b.current.Peek())
				return true
			}).Label("浏览器地址栏").Style(
				s.Grow(1), s.MinWidth(0), s.Height(30), s.Padding(0, 9), s.MarginX(3),
				s.FontSize(12), s.TextColor(t.TextPrimary), s.Background(t.Surface), s.Radius(8),
				s.BorderColor(t.SurfaceHover), s.Focused(s.BorderColor(t.Accent)),
			).OnFocus(func(focused bool) {
				if !focused {
					b.input.Set(b.current.Peek())
				}
			})
			ui.Shortcut(ui.Cmd, ui.KeyL, func() {
				input.Focus()
				input.SetTextSelection(0, math.MaxInt)
			})
			ui.Shortcut(ui.Cmd, ui.KeyR, reload)
			action(icons.Copy, "复制 URL", empty, func() { c.WriteClipboard(b.current.Peek()) })
			action(icons.ExternalLink, "在系统浏览器中打开", empty, func() {
				if address := webAddress(b.current.Peek()); address != "" {
					c.OpenURL(address)
				}
			})
		})
		ui.Box().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Background(t.Surface), s.Radius(9), s.Overflow(s.Clip)).Children(func() {
			ui.Show(empty, func() {
				browserNotice(t, icons.Globe, "网页预览", "在地址栏输入网址，或点击对话中的网页链接。", func() {
					ui.Text("也可以按住 Ctrl（Mac 上按 ⌘）点击终端中的网址。").Style(s.FontSize(11), s.TextColor(t.TextMuted))
				})
			}, func() {
				ui.Show(func() bool { return b.failure.Get() != "" }, func() {
					browserNotice(t, icons.AlertCircle, "页面无法加载", b.failure.Get, func() {
						ui.Text(b.current.Get).Selectable().Style(s.MaxWidth(s.Fill), s.SingleLine(true), s.FontSize(11), s.TextColor(t.TextMuted))
						button(t, BtnSoft, BtnSM, func() { b.reload(a.win) }, func() { treeIcon(icons.RefreshCw, 13); ui.Text("重试") }).Label("重新加载网页")
					})
				}, func() {
					ui.DynamicOn(b.view.Get, func(v *mygo.WebView) {
						if v != nil {
							ui.WebView(v).Style(s.Grow(1), s.MinHeight(0), s.Radius(9))
							b.watchHistory(c, v)
						}
					})
				})
			})
			ui.Show(b.loading.Get, func() {
				ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Height(2), s.Background(t.Accent))
			})
		})
	})
}

func browserNotice[V ui.StringValue](t design.Tokens, icon *ui.SVG, title string, message V, details func()) {
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Gap(9), s.Padding(20)).Children(func() {
		ui.Box().Style(s.Width(42), s.Height(42), s.Radius(13), s.Align(s.Center), s.Justify(s.Center), s.Background(t.AccentSoft), s.TextColor(t.Accent)).Children(func() { treeIcon(icon, 21) })
		ui.Text(title).Style(s.FontSize(15), s.FontWeight(s.Semibold), s.TextColor(t.TextPrimary))
		ui.Text(message).Style(s.FontSize(12), s.TextColor(t.TextSecondary))
		details()
	})
}

func (b *browserState) watchHistory(c *ui.Context, v *mygo.WebView) {
	// The platform doesn't emit document navigation events
	// for every in-page pushState, hash or history change.
	var cancel func()
	var syncHistory func()
	syncHistory = func() {
		if v.IsDestroyed() {
			return
		}
		page := v.Page()
		if address := page.URL(); !page.IsLoading() && address != "" && address != "about:blank" {
			b.syncPage(page, address)
			b.loading.Set(false)
		}
		cancel = c.After(time.Second, syncHistory)
	}
	cancel = c.After(time.Second, syncHistory)
	ui.OnCleanup(func() { cancel() })
}
