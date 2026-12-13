package app

import (
	"context"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"myade/internal/phone"
)

type phoneLink interface {
	View() phone.View
	Begin(netip.Addr) error
	Cancel()
	Decide(string, bool, bool) error
	Revoke(string, bool) error
	SetAccess(string, phone.Access) error
	Close()
}

type phoneAction struct{ ID, Name, Verb string }
type phonePane struct {
	link     phoneLink
	ready    bool
	state    *ui.Signal[*phone.View]
	open     *ui.Signal[bool]
	action   *ui.Signal[phoneAction]
	issue    *ui.Signal[string]
	networks []netip.Addr
}

func newPhonePane() *phonePane {
	return &phonePane{state: ui.NewSignal(&phone.View{}), open: ui.NewSignal(false), action: ui.NewSignal(phoneAction{}), issue: ui.NewSignal("")}
}

func (a *App) bindPhone(c *ui.Context) {
	p := a.phone
	if !p.ready || p.link != nil {
		return
	}
	// LOCALAPPDATA on Windows. No pairing material in workspaces, the local
	// conversation database, synchronized preferences or crash logs.
	root, err := os.UserCacheDir()
	if err != nil {
		p.issue.Set("无法打开本机设备记录")
		return
	}
	post := c.Post
	refresh := func() {
		post(func() {
			if !a.closed && p.link != nil {
				p.sync()
			}
		})
	}
	read := func(ctx context.Context, id string) (any, bool) {
		type response struct {
			body any
			ok   bool
		}
		ch := make(chan response, 1)
		post(func() {
			if ctx.Err() != nil || a.closed || a.starting.Peek() || a.onboarding.Peek() != nil {
				ch <- response{}
				return
			}
			b, ok := a.mobileReadWith(id, phone.Scope(ctx))
			ch <- response{b, ok}
		})
		select {
		case r := <-ch:
			return r.body, r.ok
		case <-ctx.Done():
			return nil, false
		}
	}
	link, err := phone.Open(filepath.Join(root, "MYade", "phone-v1.dat"), mygo.App.Version(), refresh, read)
	if err != nil {
		p.issue.Set(err.Error())
		return
	}
	link.Handle(func(ctx context.Context, run func() int) int {
		result := make(chan int, 1)
		post(func() { result <- run() })
		select {
		case n := <-result:
			return n
		case <-ctx.Done():
			return 503
		}
	}, a.mobileApply)
	p.link = link
	p.sync()
}

func (p *phonePane) sync() {
	v := p.link.View()
	p.state.Set(&v)
}
func (p *phonePane) start() {
	p.open.Set(true)
	if p.link == nil {
		if p.issue.Peek() == "" {
			p.issue.Set("请在完整桌面应用中连接手机")
		}
		return
	}
	p.networks = phone.Addresses()
	ip := p.link.View().Address
	if len(p.networks) > 0 && !slices.Contains(p.networks, ip) {
		ip = p.networks[0]
	}
	p.begin(ip)
}
func (p *phonePane) begin(ip netip.Addr) {
	p.issue.Set("")
	if err := p.link.Begin(ip); err != nil {
		p.issue.Set(err.Error())
	}
	p.sync()
}
func (p *phonePane) decide(id string, allow, remember bool) {
	if !p.open.Peek() || p.link == nil || p.state.Peek().Pending.ID != id {
		return
	}
	if err := p.link.Decide(id, allow, remember); err != nil {
		p.issue.Set(err.Error())
	} else {
		p.open.Set(false)
	}
	p.sync()
}
func (a *App) performPhoneAction(action phoneAction) {
	p := a.phone
	if action != p.action.Peek() || p.link == nil {
		return
	}
	if action.Verb == enablePhoneSend || action.Verb == enablePhoneResolve {
		p.action.Set(phoneAction{})
		a.setPhoneAccess(action.ID, action.Verb, true)
		return
	}
	if err := p.link.Revoke(action.ID, action.Verb == "删除记录"); err != nil {
		a.pushToast(err.Error(), "error")
	} else {
		a.pushToast("已"+action.Verb, "neutral")
	}
	p.action.Set(phoneAction{})
	p.sync()
}

const (
	enablePhoneSend    = "允许发送消息"
	enablePhoneResolve = "允许审批与回答"
)

func (a *App) setPhoneAccess(id, op string, enable bool) {
	p := a.phone
	if p.link == nil {
		return
	}
	for _, device := range p.link.View().Devices {
		if id != device.ID || !device.Authorized {
			continue
		}
		scope := device.Access
		switch op {
		case enablePhoneSend:
			scope.SendEnabled = enable
		case enablePhoneResolve:
			scope.ResolveEnabled = enable
		default:
			return
		}
		if err := p.link.SetAccess(id, scope); err != nil {
			a.pushToast(err.Error(), "warn")
		}
		break
	}
	p.sync()
}

func (p *phonePane) watch() {
	ui.Watch(p.open.Get, func(open, wasOpen bool) {
		if wasOpen && !open && p.link != nil {
			p.link.Cancel()
			p.issue.Set("")
			p.sync()
		}
	})
}

func (p *phonePane) online() phone.Device {
	for _, d := range p.state.Get().Devices {
		if d.Online {
			return d
		}
	}
	return phone.Device{}
}

func (p *phonePane) expiryLabel() string {
	v := p.state.Peek()
	return "有效至 " + v.Until.In(time.Local).Format("15:04:05")
}
