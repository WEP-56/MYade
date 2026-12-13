package app

import (
	"slices"
	"strings"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	qrcode "github.com/skip2/go-qrcode"
	"myade/internal/design"
	"myade/internal/icons"
	"myade/internal/phone"
)

// Keep the connection outside the scrolling project list.
func (a *App) phoneFooter(t design.Tokens) {
	p := a.phone
	ui.Column().Style(s.NoShrink(true), s.Width(s.Fill), s.Padding(7, 10, 11)).Children(func() {
		ui.DynamicOn(p.online, func(d phone.Device) {
			if d.ID == "" {
				ui.ButtonBase().Label("连接你的手机").Style(treeRowStyle(t, 38, 10), s.Gap(9), s.TextColor(t.TextSecondary), s.Background(t.Sunken), s.Hover(s.Background(t.SurfaceHover))).OnClick(p.start).Children(func() {
					treeIcon(icons.Smartphone, 16)
					ui.Text("连接你的手机").Style(s.Grow(1), s.MinWidth(0), s.FontSize(12.5), s.FontWeight(s.Medium))
					treeIcon(icons.ChevronRight, 12)
				})
				return
			}
			ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Align(s.Center), s.Gap(3), s.Radius(10), s.Background(t.Sunken), s.Padding(4)).Children(func() {
				ui.ButtonBase().Label("管理已连接设备").Tooltip(d.Name).Style(treeRowStyle(t, 40, 5), s.Width(s.Px(0)), s.Grow(1), s.MinWidth(0), s.Gap(7)).OnClick(func() { a.settingsTab.Set("connections"); a.settingsOpen.Set(true) }).Children(func() {
					ui.Icon(icons.Smartphone).Style(s.Width(17), s.Height(17), s.TextColor(t.Accent), s.NoShrink(true))
					ui.Column().Style(s.MinWidth(0), s.Grow(1), s.Gap(1)).Children(func() {
						ui.Text(d.Name).Style(s.FontSize(12), s.FontWeight(s.Medium), s.SingleLine(true))
						ui.Text("已连接").Style(s.TextColor(t.StatusOk), s.FontSize(10.5))
					})
				})
				iconButton(t, BtnGhost, BtnIconSM, icons.X, 14, "退出连接", "退出连接，下次需重新配对", func() { p.action.Set(phoneAction{d.ID, d.Name, "退出连接"}) })
			})
		})
	})
}

func (a *App) settingsPhone(t design.Tokens) {
	p := a.phone
	ui.Column().Style(s.Width(s.Fill), s.Gap(12)).Children(func() {
		settingsCard(t, func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(10), s.Width(s.Fill)).Children(func() {
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(5)).Children(func() {
					ui.Text("手机连接").Style(s.FontWeight(s.Semibold), s.FontSize(14))
					ui.Text("局域网直连，默认只读。可为每台设备单独开启操作权限。").Style(s.FontSize(12), s.TextColor(t.TextSecondary))
				})
				button(t, BtnPrimary, BtnSM, p.start, func() { treeIcon(icons.Plus, 14); ui.Text("连接手机") }).Label("连接手机")
			})
			ui.Show(func() bool { return p.state.Get().Warning != "" }, func() {
				ui.Text(func() string { return p.state.Get().Warning }).Style(s.FontSize(11.5), s.TextColor(t.StatusWarn))
			})
		})
		ui.DynamicOn(p.state.Get, func(v *phone.View) {
			for _, trusted := range []bool{true, false} {
				heading, empty := "连接记录", "暂无其他连接记录"
				if trusted {
					heading, empty = "信任的设备", "暂无信任的设备"
				}
				settingsCard(t, func() {
					ui.Text(heading).Style(s.FontSize(13), s.FontWeight(s.Semibold))
					any := false
					for _, d := range v.Devices {
						if d.Trusted != trusted {
							continue
						}
						any = true
						ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
							treeIcon(icons.Smartphone, 17)
							ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(4)).Children(func() {
								ui.Text(d.Name).Style(s.FontWeight(s.Medium), s.FontSize(12.5), s.SingleLine(true))
								status := "已退出"
								if d.Trusted {
									status = "离线 · 可自动重连"
								} else if d.Authorized {
									status = "离线 · 仅本次有效"
								}
								if d.Online {
									status = "已连接"
									if !d.Trusted {
										status += " · 仅本次有效"
									}
								}
								ui.Text(status+"   ·   "+d.Paired.Local().Format("2006-01-02 15:04:05")+" 配对").Style(s.TextColor(t.TextMuted), s.FontSize(11.5), s.SingleLine(true))
							})
							if d.Authorized {
								verb := "退出连接"
								if d.Trusted {
									verb = "撤销信任"
								}
								button(t, BtnGhost, BtnXS, func() { p.action.Set(phoneAction{d.ID, d.Name, verb}) }, func() { ui.Text(verb) }).Label(verb + "：" + d.Name)
							}
							iconButton(t, BtnGhost, BtnIconSM, icons.Trash2, 14, "删除记录："+d.Name, "删除记录并撤销授权", func() { p.action.Set(phoneAction{d.ID, d.Name, "删除记录"}) })
						})
						if d.Authorized {
							ui.Row().Style(s.Width(s.Fill), s.PaddingLeft(25), s.Align(s.Center), s.Gap(9)).Children(func() {
								for _, op := range []struct {
									verb, label string
									on          bool
								}{{enablePhoneSend, "发送消息", d.SendEnabled}, {enablePhoneResolve, "审批与回答", d.ResolveEnabled}} {
									check := ui.NewSignal(op.on)
									ui.Switch(check, "").Label(op.label + "：" + d.Name).OnChange(func() {
										// Grant only after explicit confirmation. Revoking it needs
										// no second click and affects the next queued request too.
										if check.Peek() {
											check.Set(false)
											p.action.Set(phoneAction{d.ID, d.Name, op.verb})
										} else {
											a.setPhoneAccess(d.ID, op.verb, false)
										}
									})
									ui.Text(op.label).Style(s.FontSize(12), s.TextColor(t.TextSecondary), s.MarginRight(12))
								}
							})
						}
					}
					if !any {
						ui.Text(empty).Style(s.FontSize(12), s.TextColor(t.TextMuted))
					}
				})
			}
		})
	})
}

func (a *App) phoneDialogs(t design.Tokens) {
	p := a.phone
	ui.DialogBase(p.open, func(back, panel ui.Element) {
		back.Style(s.Background(t.Backdrop))
		panel.Style(s.Width(430), s.MaxWidth(s.Fill), s.MaxHeight(s.Fill), s.Padding(20), s.Radius(18), s.Background(t.Surface), s.Shadow(t.ShadowFloat))
		ui.Column().Style(s.Width(s.Fill), s.MinHeight(0), s.Overflow(s.Scroll), s.Gap(12)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(9)).Children(func() {
				ui.Icon(icons.Smartphone).Style(s.Width(20), s.Height(20), s.TextColor(t.Accent))
				ui.Text("连接你的手机").Style(s.Grow(1), s.FontSize(18), s.FontWeight(s.Semibold))
				iconButton(t, BtnGhost, BtnIconSM, icons.X, 14, "关闭手机配对", "取消本次配对", func() { p.open.Set(false) })
			})
			ui.Show(func() bool { return p.issue.Get() != "" }, func() { ui.Text(p.issue).Style(s.TextColor(t.StatusWarn), s.FontSize(12)) })
			ui.DynamicOn(func() phone.Request { return p.state.Get().Pending }, func(req phone.Request) {
				if req.ID != "" {
					p.confirm(t, req)
					return
				}
				ui.DynamicOn(func() string { return p.state.Get().Code }, func(code string) {
					if code == "" {
						ui.Show(func() bool { return p.issue.Get() == "" }, func() {
							ui.Text("此次配对已失效，请重新生成授权码。").Style(s.TextColor(t.TextSecondary), s.FontSize(12))
						})
						button(t, BtnSoft, BtnSM, p.start, func() { treeIcon(icons.RefreshCw, 14); ui.Text("重新生成") }).Label("重新生成授权码")
						return
					}
					p.offer(t, code)
				})
			})
		})
	})
	ui.DialogFor(p.action, func(action phoneAction, panel ui.Element) {
		panel.Style(s.Width(370), s.MaxWidth(s.Fill), s.Padding(20), s.Background(t.Surface), s.Radius(16), s.Shadow(t.ShadowFloat))
		ui.Column().Style(s.Width(s.Fill), s.Gap(12)).Children(func() {
			ui.Text(action.Verb+"？").Style(s.FontSize(17), s.FontWeight(s.Semibold))
			ui.Text(action.Name).Style(s.FontSize(13), s.SingleLine(true))
			hint := "立即撤销手机授权，下次连接需重新配对。"
			style := BtnDanger
			switch action.Verb {
			case enablePhoneSend:
				hint = "这台手机可向可见的空闲会话发送文字并启动任务。仅限支持请求批准或规划模式的会话。完全访问、自动审批或自动编辑仍需在电脑端发送。"
				style = BtnPrimary
			case enablePhoneResolve:
				hint = "这台手机可以查看待审批操作的详细内容、回答问题，并逐项允许或拒绝本次操作。允许后可能执行命令或修改文件，不会授予永久权限。"
				style = BtnPrimary
			}
			if action.Verb == "删除记录" {
				hint = "同时撤销授权并删除本条配对记录，不影响会话。"
			}
			ui.Text(hint).Style(s.TextColor(t.TextSecondary), s.FontSize(12))
			ui.Row().Style(s.Justify(s.End), s.Gap(8)).Children(func() {
				button(t, BtnGhost, BtnSM, func() { p.action.Set(phoneAction{}) }, func() { ui.Text("取消") }).Label("取消设备操作")
				button(t, style, BtnSM, func() { a.performPhoneAction(action) }, func() { ui.Text(action.Verb) }).Label("确认" + action.Verb)
			})
		})
	})
}

func (p *phonePane) confirm(t design.Tokens, r phone.Request) {
	remember := ui.NewSignal(false)
	ui.Text("设备「"+r.Name+"」想要创建连接，是否授权？").Style(s.FontSize(14), s.FontWeight(s.Medium))
	ui.Column().Style(s.Width(s.Fill), s.Align(s.Center), s.Padding(14), s.Gap(5), s.Radius(12), s.Background(t.AccentSoft)).Children(func() {
		ui.Text(r.Check[:3]+"  "+r.Check[3:]).Style(s.FontSize(26), s.TextColor(t.Accent), s.FontWeight(s.Bold))
		ui.Text("请核对手机上的 6 位数字和设备名，不一致请拒绝。").Style(s.FontSize(11.5), s.TextColor(t.TextSecondary))
	})
	ui.Text("默认只读：手机可查看项目名、会话标题、任务状态和最近对话正文。其他权限请在设置 → 连接中单独开启。").Style(s.FontSize(12.5), s.LineHeight(1.5), s.TextColor(t.TextSecondary))
	ui.Checkbox(remember, "保持并记住连接").Label("保持并记住连接")
	ui.Text("同一局域网且电脑地址不变时自动重连。可在设置 → 连接中撤销。").Style(s.FontSize(11.5), s.TextColor(t.TextMuted))
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
		ui.Text(r.IP).Style(s.FontSize(11), s.Grow(1), s.TextColor(t.TextMuted))
		button(t, BtnGhost, BtnSM, func() { p.decide(r.ID, false, false) }, func() { ui.Text("拒绝") }).Label("拒绝连接")
		button(t, BtnPrimary, BtnSM, func() { p.decide(r.ID, true, remember.Peek()) }, func() { ui.Text("允许连接") }).Label("允许连接")
	})
}

func (p *phonePane) offer(t design.Tokens, code string) {
	ui.Text("手机与电脑连接同一局域网，在手机的「设置 → 连接」中扫码，或输入下方授权码。").Style(s.FontSize(12.5), s.LineHeight(1.5), s.TextColor(t.TextSecondary))
	b, err := qrcode.Encode("myade://pair/v1?code="+code, qrcode.Medium, 410)
	if err == nil {
		if bitmap, err := ui.DecodeBitmap(b); err == nil {
			ui.Image(bitmap).Fit(ui.Contain).Label("手机配对二维码").Style(s.Width(205), s.Height(205), s.Radius(10), s.AlignSelf(s.Center), s.NoShrink(true))
		}
	}
	var fields []string
	for lenRemaining := code; len(lenRemaining) > 0; lenRemaining = lenRemaining[4:] {
		fields = append(fields, lenRemaining[:4])
	}
	ui.Row().Style(s.Width(s.Fill), s.Padding(6, 12), s.Gap(5), s.Align(s.Center), s.Background(t.Sunken), s.Radius(9)).Children(func() {
		ui.Text(strings.Join(fields, " ")).Selectable().Style(s.Grow(1), s.FontSize(15), s.FontWeight(s.Semibold), s.SingleLine(true), s.TextColor(t.TextPrimary))
		iconButton(t, BtnGhost, BtnIconSM, icons.Copy, 15, "复制授权码", "复制授权码", func() {
			if p.state.Peek().Code == code {
				mygo.Clipboard.WriteText(code)
			}
		})
	})
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(7)).Children(func() {
		ui.Text("区分大小写 · "+p.expiryLabel()).Style(s.FontSize(11.5), s.TextColor(t.TextMuted), s.Grow(1))
		button(t, BtnGhost, BtnXS, p.start, func() { treeIcon(icons.RefreshCw, 13); ui.Text("换一个") }).Label("刷新授权码")
	})
	ui.Row().Style(s.Width(s.Fill), s.Gap(7), s.Align(s.Center)).Children(func() {
		treeIcon(icons.Radio, 14)
		ui.Text(p.state.Peek().Address.String()).Style(s.Grow(1), s.FontSize(12), s.TextColor(t.TextSecondary))
		if len(p.networks) > 1 {
			button(t, BtnGhost, BtnXS, func() {
				i := slices.Index(p.networks, p.state.Peek().Address)
				p.begin(p.networks[(i+1)%len(p.networks)])
			}, func() { ui.Text("切换网卡") }).Label("切换网卡")
		}
	})
	ui.Text("请勿分享二维码或授权码。如防火墙询问，仅允许专用网络。").Style(s.FontSize(11.5), s.TextColor(t.TextMuted))
}
