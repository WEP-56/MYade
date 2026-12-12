package agent

import (
	"errors"
	"sync"
)

// Keep the protocol reader and all turn transitions on the prompt worker.
// A delayed UI write can only reach the inbox captured for that exact turn.
type steerInbox struct {
	steerMu sync.Mutex
	current *steerTurn
}
type steerTurn struct {
	requests chan steerRequest
	done     chan struct{}
}
type steerRequest struct {
	text   string
	result chan error
}

func steerUnavailable() error {
	return errors.New("当前回合已结束或尚未就绪，补充消息未发送")
}

func (in *steerInbox) begin() *steerTurn {
	t := &steerTurn{requests: make(chan steerRequest), done: make(chan struct{})}
	in.steerMu.Lock()
	in.current = t
	in.steerMu.Unlock()
	return t
}

func (in *steerInbox) end() {
	in.steerMu.Lock()
	close(in.current.done)
	in.current = nil
	in.steerMu.Unlock()
}

func (in *steerInbox) PrepareSteer(text string) func() error {
	in.steerMu.Lock()
	t := in.current
	in.steerMu.Unlock()
	if t == nil {
		return steerUnavailable
	}
	return func() error {
		req := steerRequest{text: text, result: make(chan error, 1)}
		select {
		case <-t.done:
			return steerUnavailable()
		case t.requests <- req:
			// The worker owns this request now and always replies before exiting.
			return <-req.result
		}
	}
}
