package agent

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sync"
	"sync/atomic"
	"time"
)

type process struct {
	pid         int
	in          io.WriteCloser
	out, stderr io.ReadCloser
	kill        func()
	wait        func() error
}
type wire struct {
	Version string          `json:"jsonrpc,omitempty"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}
type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func (e *rpcError) Error() string { return fmt.Sprintf("RPC %d: %s", e.Code, diagnostic(e.Message)) }

type peer struct {
	p       *process
	version string
	done    chan struct{}
	once    sync.Once
	write   sync.Mutex
	mu      sync.Mutex
	pending map[string]chan wire
	seq     atomic.Uint64
	err     error
}

func newPeer(p *process, version string) *peer {
	return &peer{p: p, version: version, done: make(chan struct{}), pending: map[string]chan wire{}}
}
func (p *peer) start(handle func(wire)) {
	p.readLines(func(line []byte) error {
		var m wire
		if json.Unmarshal(line, &m) != nil || (m.Method == "" && len(m.ID) == 0) {
			return errors.New("agent stdout 不是预期的 JSONL 协议")
		}
		if m.Method != "" {
			handle(m)
			return nil
		}
		p.mu.Lock()
		c := p.pending[string(m.ID)]
		p.mu.Unlock()
		if c != nil {
			select {
			case c <- m:
			default:
			}
		}
		return nil
	})
}

func (p *peer) readLines(handle func([]byte) error) {
	// Never log untrusted stderr or raw RPC (they can contain credentials).
	go func() { _, _ = io.Copy(io.Discard, p.p.stderr) }()
	go func() { _ = p.p.wait(); _ = p.p.stderr.Close() }()
	go func() {
		scan := bufio.NewScanner(p.p.out)
		scan.Buffer(make([]byte, 64<<10), 32<<20)
		for scan.Scan() {
			if err := handle(scan.Bytes()); err != nil {
				p.fail(err)
				return
			}
		}
		err := scan.Err()
		if err == nil {
			err = errors.New("agent 进程关闭了 stdout")
		}
		p.fail(err)
	}()
}
func (p *peer) fail(err error) {
	p.once.Do(func() {
		p.err = err
		close(p.done)
		p.p.kill()
		_ = p.p.in.Close()
		_ = p.p.out.Close()
		_ = p.p.stderr.Close()
	})
}
func (p *peer) close()          { p.fail(errors.New("会话已关闭")) }
func raw(v any) json.RawMessage { b, _ := json.Marshal(v); return b }
func (p *peer) send(m wire) error {
	m.Version = p.version
	return p.sendJSON(m)
}
func (p *peer) sendJSON(m any) error {
	p.write.Lock()
	defer p.write.Unlock()
	select {
	case <-p.done:
		return p.err
	default:
	}
	// A peer that stops reading must not hang approval, cancellation or teardown.
	watchdog := time.AfterFunc(stopTimeout, func() { p.fail(errors.New("Agent 未及时读取协议消息")) })
	defer watchdog.Stop()
	if err := json.NewEncoder(p.p.in).Encode(m); err != nil {
		p.fail(err)
		return err
	}
	return nil
}
func (p *peer) request(method string, args any) (chan wire, func(), error) {
	id := fmt.Sprint(p.seq.Add(1))
	c := make(chan wire, 1)
	p.mu.Lock()
	p.pending[id] = c
	p.mu.Unlock()
	cleanup := func() { p.mu.Lock(); delete(p.pending, id); p.mu.Unlock() }
	if err := p.send(wire{ID: json.RawMessage(id), Method: method, Params: raw(args)}); err != nil {
		cleanup()
		return nil, nil, err
	}
	return c, cleanup, nil
}
func (p *peer) call(ctx context.Context, method string, args, out any) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	c, cleanup, err := p.request(method, args)
	if err != nil {
		return err
	}
	defer cleanup()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-p.done:
		return p.err
	case m := <-c:
		return decode(m, out)
	}
}
func decode(m wire, out any) error {
	if m.Error != nil {
		return m.Error
	}
	if out != nil {
		return json.Unmarshal(m.Result, out)
	}
	return nil
}
func (p *peer) notify(method string, args any) error {
	return p.send(wire{Method: method, Params: raw(args)})
}
func (p *peer) reply(id json.RawMessage, v any) error { return p.send(wire{ID: id, Result: raw(v)}) }
func (p *peer) unsupported(m wire) {
	if len(m.ID) != 0 {
		_ = p.send(wire{ID: m.ID, Error: &rpcError{Code: -32601, Message: "MYade does not implement this client method"}})
	}
}
