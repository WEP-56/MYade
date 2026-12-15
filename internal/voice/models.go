package voice

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Model exposes only the fixed catalog, never caller-supplied paths or URLs.
type Model struct {
	ID, Name  string
	Size      int64
	Installed bool
}
type modelSpec struct {
	Model
	filename, digest string
}

var catalog = [...]modelSpec{
	{Model{ID: "base", Name: "Base · Q5_1", Size: 59707625}, "ggml-base-q5_1.bin", "422f1ae452ade6f30a004d7e5c6a43195e4433bc370bf23fac9cc591f01a8898"},
	{Model{ID: "small", Name: "Small · Q5_1", Size: 190085487}, "ggml-small-q5_1.bin", "ae85e4a935d7a567bd102fe55afc16bb595bdb618e11b2fc7591bc08120411bb"},
}

func indexOf(id string) int {
	for i, spec := range catalog {
		if id == spec.ID {
			return i
		}
	}
	return -1
}
func hasModel(path string, size int64) bool {
	info, err := os.Lstat(path)
	return err == nil && info.Mode().IsRegular() && info.Size() == size
}

type fetchFunc func(context.Context, modelSpec, io.Writer) error

// Download requires a direct local user action. No automatic retry or telemetry.
func (s *Service) Download(id string) error {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return errClosed
	}
	i := indexOf(id)
	if i < 0 || s.dir == "" {
		s.mu.Unlock()
		return errors.New("语音模型或存储目录不可用")
	}
	if s.state.Downloading != "" || s.current != nil {
		s.mu.Unlock()
		return errors.New("请先完成当前录音或下载")
	}
	spec := catalog[i]
	ctx, cancel := context.WithCancel(context.Background())
	s.downloadCancel = cancel
	s.state.Downloading, s.state.Downloaded, s.state.Total, s.state.DownloadError = id, 0, spec.Size, ""
	s.mu.Unlock()
	s.notify()

	go func() {
		defer cancel()
		var tick time.Time
		err := install(ctx, s.dir, spec, s.fetch, func(n int64) {
			if time.Since(tick) < 100*time.Millisecond && n != spec.Size {
				return
			}
			tick = time.Now()
			s.mu.Lock()
			s.state.Downloaded = n
			active := !s.closed
			s.mu.Unlock()
			if active {
				s.notify()
			}
		})
		s.mu.Lock()
		s.downloadCancel = nil
		s.state.Downloading = ""
		s.state.Downloaded, s.state.Total = 0, 0
		if err == nil {
			s.state.Models[i].Installed = true
		} else if !errors.Is(err, context.Canceled) {
			s.state.DownloadError = err.Error()
		}
		active := !s.closed
		s.mu.Unlock()
		if active {
			s.notify()
		}
	}()
	return nil
}

func (s *Service) CancelDownload() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.downloadCancel != nil {
		s.downloadCancel()
	}
}

func (s *Service) Remove(id string) error {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return errClosed
	}
	i := indexOf(id)
	if i < 0 || s.dir == "" {
		s.mu.Unlock()
		return errInvalidModel
	}
	if s.current != nil || s.state.Downloading != "" {
		s.mu.Unlock()
		return errors.New("请先完成当前录音或下载")
	}
	err := os.Remove(filepath.Join(s.dir, catalog[i].filename))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		s.mu.Unlock()
		return errors.New("无法删除语音模型，请稍后重试")
	}
	s.state.Models[i].Installed = false
	s.state.DownloadError = ""
	s.mu.Unlock()
	s.notify()
	return nil
}

func checkRedirect(req *http.Request, via []*http.Request) error {
	host := strings.ToLower(req.URL.Hostname())
	if req.URL.Scheme != "https" || req.URL.User != nil || len(via) > 6 ||
		!(host == "huggingface.co" || strings.HasSuffix(host, ".huggingface.co") || strings.HasSuffix(host, ".hf.co")) {
		return errors.New("不受信任的模型下载地址")
	}
	return nil
}

func fetchModel(ctx context.Context, spec modelSpec, dst io.Writer) error {
	client := http.Client{Timeout: 20 * time.Minute, CheckRedirect: checkRedirect}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://huggingface.co/ggerganov/whisper.cpp/resolve/main/"+spec.filename, nil)
	if err != nil {
		return errInvalidModel
	}
	response, err := client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return errors.New("无法连接 Hugging Face，请检查网络后重试")
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("语音模型下载失败（HTTP %d），请重试", response.StatusCode)
	}
	if response.ContentLength >= 0 && response.ContentLength != spec.Size {
		return errInvalidModel
	}
	_, err = io.Copy(dst, io.LimitReader(response.Body, spec.Size+1))
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return errors.New("语音模型下载中断，请检查网络或磁盘空间")
	}
	return nil
}

type progressWriter struct {
	written int64
	notify  func(int64)
}

func (p *progressWriter) Write(b []byte) (int, error) {
	p.written += int64(len(b))
	p.notify(p.written)
	return len(b), nil
}

func install(ctx context.Context, dir string, spec modelSpec, fetch fetchFunc, notify func(int64)) error {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return errors.New("无法创建语音模型目录")
	}
	f, err := os.CreateTemp(dir, ".voice-*.part")
	if err != nil {
		return errors.New("无法写入语音模型目录")
	}
	defer func() { f.Close(); os.Remove(f.Name()) }()
	h := sha256.New()
	progress := &progressWriter{notify: notify}
	if err = fetch(ctx, spec, io.MultiWriter(f, h, progress)); err != nil {
		return err
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if progress.written != spec.Size || hex.EncodeToString(h.Sum(nil)) != spec.digest {
		return errInvalidModel
	}
	if f.Sync() != nil || f.Close() != nil {
		return errors.New("无法保存语音模型，请检查磁盘空间")
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if os.Rename(f.Name(), filepath.Join(dir, spec.filename)) != nil {
		return errors.New("无法安装语音模型，请稍后重试")
	}
	return nil
}
