package app

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"image/png"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo"
)

const testCaptureEngine = "http://127.0.0.1:39071/"

func TestDesignCaptureOnlyLocalEngine(t *testing.T) {
	const good = testCaptureEngine + "?vetd-offscreen=1&vetd-storage=%7B%22a%22%3A%221%22%7D"
	request := func(raw string, w, h int) json.RawMessage {
		b, _ := json.Marshal(map[string]any{"url": raw, "width": w, "height": h, "format": "png", "sessionKey": "design-raster:39071:delivery", "timeoutMs": 99000, "settleMs": 6000})
		return b
	}
	r, origin, err := parseDesignCapture(testCaptureEngine, request(good, 375, 812))
	if err != nil || origin != "http://127.0.0.1:39071" || r.URL != good || r.TimeoutMs != 60000 || r.SettleMs != 5000 || r.Format != "png" {
		t.Fatalf("unexpected request %+v %q %v", r, origin, err)
	}
	for _, bad := range []string{
		"http://127.0.0.1:39072/?vetd-offscreen=1", "http://127.0.0.1:39071@remote.invalid/?vetd-offscreen=1",
		"http://localhost:39071/?vetd-offscreen=1", "file:///tmp/demo", "mygo://frontend/", "javascript:alert(1)",
		testCaptureEngine + "another?vetd-offscreen=1", testCaptureEngine + "?vetd-offscreen=1&url=http://remote.invalid",
		testCaptureEngine + "?vetd-offscreen=1&vetd-offscreen=0", testCaptureEngine + "?vetd-offscreen=1#foo",
		testCaptureEngine, testCaptureEngine + "?vetd-offscreen=0",
	} {
		if _, _, err := parseDesignCapture(testCaptureEngine, request(bad, 1, 1)); err == nil {
			t.Errorf("accepted %s", bad)
		}
	}
	for _, base := range []string{"https://127.0.0.1:39071/", "http://localhost:39071/", "http://127.0.0.1:0/", "http://127.0.0.1:65536/", "http://example.invalid/"} {
		if _, _, err := parseDesignCapture(base, request(base+"?vetd-offscreen=1", 1, 1)); err == nil {
			t.Errorf("accepted origin %s", base)
		}
	}
	for _, payload := range []json.RawMessage{
		request(good, 0, 1), request(good, 1, 4097), request(good, -1, -1), bytes.Repeat([]byte{'x'}, (1<<20)+1),
		json.RawMessage(`{"url":"` + good + `","width":100,"height":100,"format":"gif"}`),
		json.RawMessage(`{"url":"` + good + `","width":100,"height":100,"clip":{"x":96,"y":0,"width":8,"height":1}}`),
	} {
		if _, _, err := parseDesignCapture(testCaptureEngine, payload); err == nil {
			t.Error("accepted invalid capture parameters")
		}
	}
}

func TestDesignCaptureWindow(t *testing.T) {
	r := designCaptureRequest{Width: 390, Height: 844, PixelRatio: .25, ExactPixelRatio: true}
	a, b := r.windowOptions(1), r.windowOptions(1)
	if a.URL != "" || !a.Hidden || !a.Frameless || !a.SkipTaskbar || !a.DisableFocus || !a.UseContentSize ||
		!a.Page.Untrusted || a.Page.DevTools != mygo.DevToolsDisabled || a.Page.Session == nil || !a.Page.Session.IsEphemeral() ||
		a.Page.Session == b.Page.Session || a.Page.PreloadScript != "" || len(a.Page.TrustedOrigins) > 0 {
		t.Fatal("capture must be dedicated, hidden, isolated and created before navigation")
	}
	if a.Width != 98 || a.Page.ZoomFactor != 98.0/390 {
		t.Fatalf("incorrect exact zoom: %d @ %g", a.Width, a.Page.ZoomFactor)
	}
	if opts := r.windowOptions(1.25); opts.Width != 390 || opts.Page.ZoomFactor != 1 {
		t.Fatal("fractional screen should preserve CSS borders")
	}
	r.PixelRatio = 200
	if opts := r.windowOptions(1); opts.Page.ZoomFactor != 4 {
		t.Fatal("requested ratio must be capped at four")
	}
	r.Width, r.Height = 4096, 4096
	for _, dpi := range []float64{1, 1.25, 2, 3, 4} {
		opts := r.windowOptions(dpi)
		if opts.Width > 4096 || opts.Height > 4096 || float64(opts.Width*opts.Height)*dpi*dpi > 25<<20 || math.Abs(float64(opts.Width)/opts.Page.ZoomFactor-4096) > 1 {
			t.Fatalf("DPI %v: %dx%d @ %v", dpi, opts.Width, opts.Height, opts.Page.ZoomFactor)
		}
	}
}

func TestDesignCaptureWaitAndProbe(t *testing.T) {
	r := designCaptureRequest{PrepareScript: "window.prepare()", ReadyExpression: "window.__vetdPainted === 'card';", ProbeScript: "({height:212})"}
	i := 0
	eval := func(ctx context.Context, expr string) (any, error) {
		i++
		switch i {
		case 1:
			if !strings.Contains(expr, r.PrepareScript) {
				t.Errorf("no prepare")
			}
			return nil, nil
		case 2:
			return nil, errors.New("Vite reload")
		case 3:
			if !strings.Contains(expr, "__vetdPainted") {
				t.Error("no paint check")
			}
			return true, nil
		case 4:
			if !strings.Contains(expr, r.ProbeScript) {
				t.Error("no probe")
			}
			return `{"height":212}`, nil
		}
		t.Fatalf("unexpected eval call %d", i)
		return nil, nil
	}
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	if err := r.prepare(ctx, eval); err != nil {
		t.Fatal(err)
	}
	if p, ok := r.probe(ctx, eval).(json.RawMessage); !ok || string(p) != `{"height":212}` {
		t.Fatalf("probe: %s", p)
	}
	fail := func(context.Context, string) (any, error) { return nil, errors.New("failed probe") }
	if r.probe(ctx, fail) != nil {
		t.Error("probe failure should be non-fatal")
	}
	cancel()
	r.PrepareScript = ""
	if err := r.prepare(ctx, fail); !errors.Is(err, context.Canceled) {
		t.Fatalf("not canceled: %v", err)
	}
}

func TestDesignCaptureEncode(t *testing.T) {
	var src bytes.Buffer
	page := image.NewRGBA(image.Rect(0, 0, 6, 4))
	for x := 2; x < 6; x++ {
		for y := 2; y < 4; y++ {
			page.Set(x, y, color.RGBA{255, 0, 0, 255})
		}
	}
	if err := png.Encode(&src, page); err != nil {
		t.Fatal(err)
	}
	for _, format := range []string{"png", "jpeg"} {
		payload := json.RawMessage(`{"url":"` + testCaptureEngine + `?vetd-offscreen=1","width":3,"height":2,"format":"` + format + `","quality":1,"clip":{"x":1,"y":1,"width":2,"height":1}}`)
		r, _, err := parseDesignCapture(testCaptureEngine, payload)
		if err != nil {
			t.Fatal(err)
		}
		result, err := r.encode(src.Bytes(), json.RawMessage(`{"ok":true}`))
		if err != nil || result.ScaleFactor != 2 {
			t.Fatalf("capture: %v scale %v", err, result.ScaleFactor)
		}
		data, found := strings.CutPrefix(result.DataURL, "data:image/"+format+";base64,")
		if !found {
			t.Fatal("wrong format")
		}
		b, err := base64.StdEncoding.DecodeString(data)
		if err != nil {
			t.Fatal(err)
		}
		got, kind, err := image.Decode(bytes.NewReader(b))
		if err != nil || kind != format || got.Bounds() != image.Rect(0, 0, 4, 2) {
			t.Fatalf("invalid clip %s: %v", kind, err)
		}
		red, green, blue, _ := got.At(0, 0).RGBA()
		if red < 64000 || green > 1024 || blue > 1024 {
			t.Fatalf("incorrect crop: %d/%d/%d", red, green, blue)
		}
		encoded, _ := json.Marshal(result)
		if !bytes.Contains(encoded, []byte(`"probe":{"ok":true}`)) {
			t.Error("probe JSON was double encoded")
		}
		if _, err := r.encode(nil, nil); err == nil {
			t.Error("empty screenshot accepted")
		}
	}
}
