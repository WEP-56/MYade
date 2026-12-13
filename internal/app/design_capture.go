package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
)

// Wire format and zoom rules follow Open Vetta's PluginOffscreenCaptureOptions
// and offscreen-capture-service.ts. The renderer supplies the frame, scroll and
// tile expressions; they must never be evaluated in MYade's own page.
type designCaptureRequest struct {
	URL                                         string
	Width, Height                               int
	PrepareScript, ReadyExpression, ProbeScript string
	TimeoutMs, SettleMs                         int
	Format                                      string
	Quality                                     *float64
	PixelRatio                                  float64
	ExactPixelRatio                             bool
	Clip                                        *struct{ X, Y, Width, Height int }
}

const captureMaxDIP = 4096

// Limit live renderers and large bitmap encodes across projects. Use a fresh
// ephemeral profile per shot even for sessionKey requests: a project can go
// away and a new Vite instance can reuse its port between two calls.
var designCaptureSlots = make(chan struct{}, 2)

func parseDesignCapture(engineURL string, payload json.RawMessage) (designCaptureRequest, string, error) {
	var r designCaptureRequest
	if len(payload) > 1<<20 || json.Unmarshal(payload, &r) != nil {
		return r, "", errors.New("无效的设计截图请求")
	}
	// Only a host-owned Vite process, never a port or origin chosen by content.
	base, err := url.Parse(engineURL)
	if err != nil || base.Scheme != "http" || base.Hostname() != "127.0.0.1" || base.User != nil || base.Port() == "" {
		return r, "", errors.New("未找到本地设计引擎")
	}
	port, err := strconv.Atoi(base.Port())
	if err != nil || port < 1 || port > 65535 || base.Host != "127.0.0.1:"+strconv.Itoa(port) {
		return r, "", errors.New("无效的设计引擎端口")
	}
	origin := "http://" + base.Host
	u, err := url.Parse(r.URL)
	if err != nil || !strings.HasPrefix(r.URL, origin+"/?") || u.EscapedPath() != "/" || u.Fragment != "" {
		return r, "", errors.New("仅允许当前设计引擎的离屏页面")
	}
	q, err := url.ParseQuery(u.RawQuery)
	if err != nil || q.Get("vetd-offscreen") != "1" || len(q["vetd-offscreen"]) != 1 || len(q["vetd-storage"]) > 1 || len(q) != 1+len(q["vetd-storage"]) {
		return r, "", errors.New("无效的离屏页面参数")
	}
	if r.Width < 1 || r.Height < 1 || r.Width > captureMaxDIP || r.Height > captureMaxDIP {
		return r, "", errors.New("截图视口宽高需在 1–4096 之间，请分块截图")
	}
	if c := r.Clip; c != nil && (c.X < 0 || c.Y < 0 || c.Width < 1 || c.Height < 1 || c.X > r.Width-c.Width || c.Y > r.Height-c.Height) {
		return r, "", errors.New("截图裁剪区域超出视口")
	}
	if r.Format == "" {
		r.Format = "jpeg"
	}
	if r.Format != "png" && r.Format != "jpeg" {
		return r, "", errors.New("仅支持 PNG 或 JPEG 截图")
	}
	if r.TimeoutMs <= 0 {
		r.TimeoutMs = 20000
	}
	r.TimeoutMs = min(r.TimeoutMs, 60000)
	r.SettleMs = max(0, min(r.SettleMs, 5000))
	return r, origin, nil
}

func (r designCaptureRequest) windowOptions(scale float64) mygo.WindowOptions {
	if scale <= 0 {
		scale = 1
	}
	zoom := 1.0
	if r.PixelRatio > 0 {
		zoom = min(4, r.PixelRatio) / scale
		if !r.ExactPixelRatio {
			zoom = max(1, zoom)
		} else if math.Abs(scale-math.Round(scale)) > 0.01 {
			// Match the visible fractional-DPI layout for thin borders.
			zoom = 1
		}
	}
	// Cap at 4096 logical pixels and bound physical memory even at high DPI.
	fit := float64(captureMaxDIP) / float64(max(r.Width, r.Height))
	fit = min(fit, 8192/(scale*float64(max(r.Width, r.Height))), math.Sqrt(float64(24<<20)/float64(r.Width*r.Height))/scale)
	zoom = max(.25, min(zoom, fit))
	width := max(1, int(math.Round(float64(r.Width)*zoom)))
	if r.ExactPixelRatio {
		width = max(width, (r.Width+3)/4)
		zoom = float64(width) / float64(r.Width)
	}
	height := min(captureMaxDIP, max(1, int(math.Round(float64(r.Height)*zoom))))
	// A standalone WebView2 controller stays visible inside its hidden HWND.
	// An embedded WebView would stop painting as soon as its host was hidden.
	return mygo.WindowOptions{
		Width: width, Height: height, UseContentSize: true, Hidden: true,
		Frameless: true, SkipTaskbar: true, DisableFocus: true, DisableResize: true,
		Page: mygo.PageOptions{
			Untrusted: true, Session: mygo.NewEphemeralSession(), DevTools: mygo.DevToolsDisabled,
			ZoomFactor: zoom, BackgroundThrottling: mygo.ThrottlingOff,
		},
	}
}

func captureDesignPage(parent context.Context, engineURL string, payload json.RawMessage) (any, error) {
	req, origin, err := parseDesignCapture(engineURL, payload)
	if err != nil {
		return nil, err
	}
	if !mygo.App.IsReady() {
		return nil, errors.New("原生截图窗口尚未就绪")
	}
	ctx, cancel := context.WithTimeout(parent, time.Duration(req.TimeoutMs)*time.Millisecond)
	defer cancel()
	select {
	case designCaptureSlots <- struct{}{}:
		defer func() { <-designCaptureSlots }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	opts := req.windowOptions(mygo.Screen.PrimaryDisplay().ScaleFactor)
	pngBytes, probe, err := req.render(ctx, origin, opts)
	if err != nil {
		if ctx.Err() != nil {
			return nil, fmt.Errorf("离屏截图未完成：%w", ctx.Err())
		}
		return nil, err
	}
	// A timed-out optional probe must not invalidate pixels captured on time.
	// Respect caller cancellation throughout encoding.
	if parent.Err() != nil {
		return nil, parent.Err()
	}
	result, err := req.encode(pngBytes, probe)
	if parent.Err() != nil {
		return nil, parent.Err()
	}
	return result, err
}

func (r designCaptureRequest) render(ctx context.Context, origin string, opts mygo.WindowOptions) ([]byte, any, error) {
	w := mygo.NewWindow(opts)
	if w.IsDestroyed() {
		return nil, nil, errors.New("无法创建离屏窗口")
	}
	defer w.Destroy()
	// CapturePage has no Context; destroying the window also wakes its waiter.
	stop := context.AfterFunc(ctx, w.Destroy)
	defer stop()
	page := w.Page()
	page.SetAudioMuted(true)
	loaded := make(chan bool, 1)
	signal := func(ok bool) {
		select {
		case loaded <- ok:
		default:
		}
	}
	page.OnWillNavigate(func(e *mygo.NavigateEvent) {
		if !strings.HasPrefix(e.URL, origin+"/") {
			e.PreventDefault()
		}
	})
	page.OnDidFinishLoad(func() { signal(true) })
	page.OnDidFailLoad(func(*mygo.LoadError) { signal(false) })
	page.OnRenderProcessGone(func(string) { signal(false) })
	w.OnClosed(func() { signal(false) })
	if err := page.LoadURL(r.URL); err != nil {
		return nil, nil, errors.New("无法打开设计引擎离屏页面")
	}
	select {
	case <-ctx.Done():
		return nil, nil, ctx.Err()
	case ok := <-loaded:
		if !ok {
			return nil, nil, errors.New("设计引擎离屏页面加载失败")
		}
	}
	page.SetZoomFactor(opts.Page.ZoomFactor)
	eval := func(ctx context.Context, expr string) (any, error) {
		if !strings.HasPrefix(page.URL(), origin+"/") {
			return nil, errors.New("设计页面已跳转")
		}
		return page.EvalContext(ctx, expr)
	}
	if err := r.prepare(ctx, eval); err != nil {
		return nil, nil, err
	}
	// The engine also waits on RAF. Fail instead of returning a blank preview
	// on runtimes where hidden web views cannot paint. Never show this window.
	tolerance := int(math.Ceil(1 / opts.Page.ZoomFactor))
	verify := fmt.Sprintf("new Promise(resolve => requestAnimationFrame(() => requestAnimationFrame(() => resolve(Math.abs(innerWidth-%d)<=%d && Math.abs(innerHeight-%d)<=%d))))", r.Width, tolerance, r.Height, tolerance)
	if ok, err := eval(ctx, verify); err != nil || ok != true {
		return nil, nil, errors.New("离屏页面未在指定视口完成绘制")
	}
	pngBytes, err := w.CapturePage()
	if err != nil || ctx.Err() != nil || !strings.HasPrefix(page.URL(), origin+"/") {
		return nil, nil, errors.New("无法捕获设计页面，请检查 WebView2 是否支持离屏绘制")
	}
	return pngBytes, r.probe(ctx, eval), nil
}

type designPageEval func(context.Context, string) (any, error)

func (r designCaptureRequest) prepare(ctx context.Context, eval designPageEval) error {
	if s := strings.TrimSpace(r.PrepareScript); s != "" {
		if _, err := eval(ctx, "(async()=>{\n"+s+"\n})()"); err != nil {
			return errors.New("设计帧初始化失败")
		}
	}
	if s := strings.TrimRight(r.ReadyExpression, " \t\r\n;"); s != "" {
		for {
			ok, err := eval(ctx, "!!(await (\n"+s+"\n))")
			if err == nil && ok == true {
				break
			}
			// Vite may reload mid-frame. The preset's rearmOnReload expression
			// prepares the target again once the new document is available.
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(100 * time.Millisecond):
			}
		}
	}
	if r.SettleMs > 0 {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Duration(r.SettleMs) * time.Millisecond):
		}
	}
	return ctx.Err()
}

func (r designCaptureRequest) probe(ctx context.Context, eval designPageEval) any {
	s := strings.TrimRight(r.ProbeScript, " \t\r\n;")
	if s == "" {
		return nil
	}
	probeCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	// Best effort: layout metadata cannot invalidate an already captured page.
	v, err := eval(probeCtx, "(async()=>{const s=JSON.stringify(await (\n"+s+"\n));return s && s.length<=262144 ? s : null})()")
	raw, ok := v.(string)
	if err != nil || !ok || len(raw) > 1<<20 || !json.Valid([]byte(raw)) {
		return nil
	}
	return json.RawMessage(raw)
}
