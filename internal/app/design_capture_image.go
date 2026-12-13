package app

import (
	"bytes"
	"encoding/base64"
	"errors"
	"image"
	"image/draw"
	"image/jpeg"
	"image/png"
	"math"
)

type designCaptureResult struct {
	DataURL     string  `json:"dataUrl"`
	ScaleFactor float64 `json:"scaleFactor"`
	Probe       any     `json:"probe,omitempty"`
}

func (r designCaptureRequest) encode(src []byte, probe any) (designCaptureResult, error) {
	var result designCaptureResult
	cfg, err := png.DecodeConfig(bytes.NewReader(src))
	if err != nil || cfg.Width > 8200 || cfg.Height > 8200 || cfg.Width*cfg.Height > 25<<20 || len(src) > 100<<20 {
		return result, errors.New("截图尺寸过大或 WebView2 未返回有效位图")
	}
	// Report physical pixels actually returned, not the requested pixelRatio.
	sx, sy := float64(cfg.Width)/float64(r.Width), float64(cfg.Height)/float64(r.Height)
	if r.Clip != nil || r.Format != "png" {
		page, err := png.Decode(bytes.NewReader(src))
		if err != nil {
			return result, errors.New("无法解码离屏截图")
		}
		rect := page.Bounds()
		if c := r.Clip; c != nil {
			px := func(x int) int { return int(math.Round(float64(x) * sx)) }
			py := func(y int) int { return int(math.Round(float64(y) * sy)) }
			rect = image.Rect(px(c.X), py(c.Y), px(c.X+c.Width), py(c.Y+c.Height))
			if rect.Empty() || !rect.In(page.Bounds()) {
				return result, errors.New("无效的截图裁剪范围")
			}
		}
		var buf bytes.Buffer
		dst := image.NewRGBA(image.Rect(0, 0, rect.Dx(), rect.Dy()))
		if r.Format == "jpeg" {
			draw.Draw(dst, dst.Bounds(), image.White, image.Point{}, draw.Src)
			draw.Draw(dst, dst.Bounds(), page, rect.Min, draw.Over)
			quality := 92
			if r.Quality != nil {
				quality = int(math.Round(max(.01, min(1, *r.Quality)) * 100))
			}
			err = jpeg.Encode(&buf, dst, &jpeg.Options{Quality: quality})
		} else {
			draw.Draw(dst, dst.Bounds(), page, rect.Min, draw.Src)
			err = png.Encode(&buf, dst)
		}
		if err != nil {
			return result, errors.New("截图编码失败")
		}
		src = buf.Bytes()
	}
	result.DataURL = "data:image/" + r.Format + ";base64," + base64.StdEncoding.EncodeToString(src)
	result.ScaleFactor = sx
	result.Probe = probe
	return result, nil
}
