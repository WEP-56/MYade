package agent

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"
)

// agy 1.5.x doesn't publish internal retries over ACP. Only consider the
// default log of this exact process, created during the handshake. A wrapper,
// different location or changed format simply leaves ACP in sole control.
func agyProcessLog(c Config, pid int, started time.Time) string {
	key := "HOME"
	if runtime.GOOS == "windows" {
		key = "USERPROFILE"
	}
	home := c.env[key]
	if home == "" {
		home, _ = os.UserHomeDir()
	}
	if !filepath.IsAbs(home) || pid <= 0 {
		return ""
	}
	dir := filepath.Join(home, ".gemini", "antigravity-cli", "log")
	end := time.Now()
	for at := started.Truncate(time.Second); !at.After(end); at = at.Add(time.Second) {
		name := fmt.Sprintf("acp-server-%s-%d.log", at.Format("20060102_150405"), pid)
		path := filepath.Join(dir, name)
		if info, err := os.Lstat(path); err == nil && info.Mode().IsRegular() {
			return path
		}
	}
	return ""
}

type agyRetries struct {
	file  *os.File
	timer *time.Ticker
	tick  <-chan time.Time
	buf   []byte
}

// Start at EOF for every prompt. No idle watcher, cross-turn replay, or
// additional model request. All reads run on the prompt worker.
func watchAgyRetries(path string) agyRetries {
	if path == "" {
		return agyRetries{}
	}
	f, err := os.Open(path)
	if err != nil {
		return agyRetries{}
	}
	if _, err := f.Seek(0, io.SeekEnd); err != nil {
		f.Close()
		return agyRetries{}
	}
	t := time.NewTicker(300 * time.Millisecond)
	return agyRetries{file: f, timer: t, tick: t.C, buf: make([]byte, 0, 64<<10)}
}

func (r *agyRetries) close() {
	if r.file != nil {
		r.timer.Stop()
		r.file.Close()
		r.tick, r.file = nil, nil
	}
}

func (r *agyRetries) next() string {
	n, err := r.file.Read(r.buf[len(r.buf):cap(r.buf)])
	if err != nil && err != io.EOF {
		r.close()
		return ""
	}
	if n == 0 {
		return ""
	}
	r.buf = r.buf[:len(r.buf)+n]
	rest := r.buf
	var status string
	for {
		i := bytes.IndexByte(rest, '\n')
		if i < 0 {
			break
		}
		if s := agyRetryStatus(rest[:i]); s != "" {
			status = s
		}
		rest = rest[i+1:]
	}
	r.buf = r.buf[:copy(r.buf, rest)]
	if len(r.buf) == cap(r.buf) {
		r.buf = r.buf[:0]
	}
	return status
}

// Never forward raw logs, request IDs, error bodies or unrelated failures
// such as title generation. Both Gemini and custom endpoints are supported.
var agyRetryLine = regexp.MustCompile(`^I[0-9]{4} [0-9:.]+ +[0-9]+ machine_generate\.go:[0-9]+\] Run: attempt ([0-9]{1,4}) failed \((?:Error |request failed \(code )(429|503)[,)].*\), retrying in ([0-9.msµnh]+)\r?$`)

func agyRetryStatus(line []byte) string {
	m := agyRetryLine.FindSubmatch(line)
	if m == nil {
		return ""
	}
	delay, err := time.ParseDuration(string(m[3]))
	if err != nil {
		return ""
	}
	reason := "请求受限"
	if string(m[2]) == "503" {
		reason = "服务暂不可用"
		if bytes.Contains(line, []byte(`"model_not_found"`)) {
			reason = "模型不可用"
		}
	}
	seconds := strings.TrimSuffix(fmt.Sprintf("%.1f", delay.Seconds()), ".0")
	return fmt.Sprintf("HTTP %s · %s · 第 %s 次重试（等待 %s 秒）", m[2], reason, m[1], seconds)
}
