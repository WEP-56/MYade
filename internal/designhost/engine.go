package designhost

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net"
	"os/exec"
	"path/filepath"
	"strconv"
	"sync"
	"time"
)

type engine struct {
	URL    string `json:"url"`
	Port   int    `json:"port"`
	cancel context.CancelFunc
	done   chan struct{}
	ready  chan struct{}
	err    error
}

func (h *Host) ownsEngine(url string) bool {
	h.engineMu.Lock()
	defer h.engineMu.Unlock()
	for _, e := range h.engines {
		select {
		case <-e.ready:
			if e.err == nil && url == e.URL {
				return true
			}
		default:
		}
	}
	return false
}
func (h *Host) stopEngine(dir string) {
	h.engineMu.Lock()
	defer h.engineMu.Unlock()
	if e := h.engines[dir]; e != nil {
		delete(h.engines, dir)
		e.cancel()
	}
}
func (h *Host) pruneEngines() {
	h.engineMu.Lock()
	defer h.engineMu.Unlock()
	for dir, e := range h.engines {
		if _, err := h.scope(dir, false); err != nil {
			delete(h.engines, dir)
			e.cancel()
		}
	}
}
func (h *Host) startEngine(ctx context.Context, dir string) (*engine, error) {
	h.engineMu.Lock()
	e := h.engines[dir]
	if e == nil {
		if len(h.engines) >= 12 {
			h.engineMu.Unlock()
			return nil, errors.New("请先关闭部分设计画布")
		}
		runCtx, cancel := context.WithCancel(h.ctx)
		e = &engine{ready: make(chan struct{}), done: make(chan struct{}), cancel: cancel}
		h.engines[dir] = e
		go func() {
			defer close(e.done)
			defer cancel()
			if err := h.serveEngine(runCtx, dir, e); err != nil {
				e.err = err
				close(e.ready)
			}
			h.engineMu.Lock()
			defer h.engineMu.Unlock()
			if h.engines[dir] == e {
				delete(h.engines, dir)
			}
		}()
	}
	h.engineMu.Unlock()
	select {
	case <-e.ready:
		return e, e.err
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-h.ctx.Done():
		return nil, errInactive
	}
}
func (h *Host) vite(ctx context.Context, dir string, args ...string) (*exec.Cmd, error) {
	prepare, cancel := context.WithTimeout(ctx, 4*time.Minute)
	defer cancel()
	root, err := h.ensureEngine(prepare)
	if err != nil {
		return nil, err
	}
	if _, err = h.scope(dir, false); err != nil {
		return nil, err
	}
	cmd, err := nodeCmd(ctx, root, append([]string{"node_modules/vite/bin/vite.js"}, args...)...)
	if err != nil {
		return nil, err
	}
	cmd.Env = append(cmd.Env, "VETD_SRC="+dir, "MYADE_DESIGN_ORIGIN="+h.origin)
	return cmd, nil
}

// Vite prints its Local URL only after it successfully bound the requested
// port. Do not treat an unrelated server already on that port as our renderer.
type startupLog struct {
	boundedLog
	announced chan struct{}
	once      sync.Once
	url       string
}

func (l *startupLog) Write(p []byte) (int, error) {
	n, err := l.boundedLog.Write(p)
	if bytes.Contains(l.buf.Bytes(), []byte(l.url)) {
		l.once.Do(func() { close(l.announced) })
	}
	return n, err
}

func (h *Host) serveEngine(ctx context.Context, dir string, e *engine) error {
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return err
	}
	e.Port = ln.Addr().(*net.TCPAddr).Port
	e.URL = "http://" + ln.Addr().String() + "/"
	cmd, err := h.vite(ctx, dir, "--host", "127.0.0.1", "--port", strconv.Itoa(e.Port), "--strictPort", "--clearScreen", "false")
	ln.Close()
	if err != nil {
		return err
	}
	log := &startupLog{announced: make(chan struct{}), url: e.URL}
	cmd.Stdout = log
	cmd.Stderr = log
	release, err := launch(cmd)
	if err != nil {
		return err
	}
	defer release()
	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()
	timer := time.NewTimer(40 * time.Second)
	defer timer.Stop()
	select {
	case <-log.announced:
		close(e.ready)
		<-exited
		return nil
	case err = <-exited:
		return fmt.Errorf("Vite 启动失败（%v）：%s", err, log.String())
	case <-ctx.Done():
		<-exited
		return ctx.Err()
	case <-timer.C:
		e.cancel()
		<-exited
		return fmt.Errorf("Vite 启动超时：%s", log.String())
	}
}
func (h *Host) build(ctx context.Context, dir, out string) error {
	if !same(out, filepath.Join(dir, ".vetd-build")) {
		return errScope
	}
	p, err := h.scope(out, false)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 4*time.Minute)
	defer cancel()
	cmd, err := h.vite(ctx, dir, "build", "--outDir", p.absolute(), "--emptyOutDir")
	if err != nil {
		return err
	}
	_, err = run(cmd)
	return err
}
