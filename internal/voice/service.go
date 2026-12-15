// Package voice implements private push-to-talk dictation. It owns neither
// application preferences nor a chat draft. All microphone access requires Start.
package voice

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

const (
	sampleRate = 16000
	maxSamples = 120 * sampleRate
)

var (
	errClosed       = errors.New("语音输入已关闭")
	errNoSpeech     = errors.New("没听清，请按住快捷键再说一次")
	errUnavailable  = errors.New("未找到可用的本地语音引擎，请重新安装 MYade")
	errInvalidModel = errors.New("语音模型缺失或校验失败，请在设置中重新下载")
	errTooLong      = errors.New("单次录音请控制在两分钟内")
	errTranscribe   = errors.New("本地转写失败，请重试")
)

// State is a detached, nonblocking snapshot; levels are normalized to [0,1].
type State struct {
	Phase string // idle, starting, recording, transcribing
	Level float64
	Bands [21]float64

	Models            []Model
	Downloading       string
	Downloaded, Total int64
	DownloadError     string
}

type result struct {
	text string
	err  error
}
type recording struct {
	cancel context.CancelFunc
	stop   chan struct{}
}

type captureFunc func(context.Context, <-chan struct{}, func(), func([]int16) error) error
type decodeFunc func(context.Context, modelSpec, string, <-chan []int16) (string, error)

type Service struct {
	mu             sync.Mutex
	state          State
	current        *recording
	pending        result
	closed         bool
	downloadCancel context.CancelFunc

	dir     string
	notify  func()
	device  chan struct{}
	capture captureFunc
	decode  decodeFunc
	fetch   fetchFunc
}

// New does not create any files, make network requests, or open the microphone.
// The optional directory is the application's private data directory.
// notify may run on any thread and should only schedule a UI refresh.
func New(dir string, notify func()) *Service {
	if dir == "" {
		if base, err := os.UserConfigDir(); err == nil {
			dir = filepath.Join(base, "MYade")
		}
	}
	if filepath.IsAbs(dir) {
		dir = filepath.Join(dir, "voice")
	} else {
		dir = ""
	}
	if notify == nil {
		notify = func() {}
	}
	s := &Service{dir: dir, notify: notify, device: make(chan struct{}, 1), capture: recordMicrophone, decode: decodeLocal, fetch: fetchModel}
	s.state.Phase = "idle"
	for _, spec := range catalog {
		m := spec.Model
		if dir != "" {
			m.Installed = hasModel(filepath.Join(dir, spec.filename), spec.Size)
		}
		s.state.Models = append(s.state.Models, m)
	}
	return s
}

func (s *Service) Snapshot() State {
	s.mu.Lock()
	defer s.mu.Unlock()
	copy := s.state
	copy.Models = slices.Clone(copy.Models)
	return copy
}

// Start reserves the next recording. An unconsumed result can never be
// overwritten by another hotkey press (or delivered to the wrong draft).
func (s *Service) Start(model string) error {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return errClosed
	}
	if s.current != nil || s.pending.err != nil || s.pending.text != "" {
		s.mu.Unlock()
		return errors.New("上一次语音输入还未完成")
	}
	i := indexOf(model)
	if i < 0 || !s.state.Models[i].Installed || s.state.Downloading == model {
		s.mu.Unlock()
		return errors.New("请先在「设置 → 语音输入」下载所选模型")
	}
	ctx, cancel := context.WithCancel(context.Background())
	rec := &recording{cancel: cancel, stop: make(chan struct{})}
	s.current = rec
	s.state.Phase = "starting"
	s.mu.Unlock()
	go s.run(ctx, rec, catalog[i])
	s.notify()
	return nil
}

// Stop seals the recording. Cancel, including while decoding, discards it.
func (s *Service) Stop() {
	s.mu.Lock()
	if s.current == nil || s.state.Phase == "transcribing" {
		s.mu.Unlock()
		return
	}
	s.setPhase("transcribing")
	close(s.current.stop)
	s.mu.Unlock()
	s.notify()
}

func (s *Service) setPhase(phase string) {
	s.state.Phase = phase
	s.state.Level = 0
	s.state.Bands = [21]float64{}
}

func (s *Service) discardLocked() {
	if s.current != nil {
		s.current.cancel()
		s.current = nil
	}
	s.pending = result{}
	s.setPhase("idle")
}

func (s *Service) Cancel() {
	s.mu.Lock()
	changed := s.current != nil || s.pending.err != nil || s.pending.text != ""
	s.discardLocked()
	s.mu.Unlock()
	if changed {
		s.notify()
	}
}

func (s *Service) Close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closed = true
	s.discardLocked()
	if s.downloadCancel != nil {
		s.downloadCancel()
	}
}

// TakeResult returns ("", nil) only if there is no pending result.
func (s *Service) TakeResult() (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := s.pending
	s.pending = result{}
	return out.text, out.err
}

func (s *Service) run(ctx context.Context, rec *recording, spec modelSpec) {
	defer rec.cancel()
	// A cancelled WinMM device must be released before opening its successor.
	select {
	case s.device <- struct{}{}:
		defer func() { <-s.device }()
	case <-ctx.Done():
		return
	}
	if ctx.Err() != nil {
		return
	}
	var out result
	select {
	case <-rec.stop:
		out.err = errNoSpeech
	default:
		out = s.recordAndDecode(ctx, rec, spec)
	}
	s.mu.Lock()
	if s.current != rec || ctx.Err() != nil {
		s.mu.Unlock()
		return
	}
	if errors.Is(out.err, errInvalidModel) {
		s.state.Models[indexOf(spec.ID)].Installed = false
	}
	if out.err != nil {
		out.text = ""
	} else if out.text = strings.TrimSpace(out.text); out.text == "" {
		out.err = errNoSpeech
	}
	s.pending = out
	s.current = nil
	s.setPhase("idle")
	s.mu.Unlock()
	s.notify()
}

func (s *Service) recordAndDecode(parent context.Context, rec *recording, spec modelSpec) result {
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	// Preheat the local worker while recording, not after key-up. The pipe
	// stays empty until Stop. Cancel never supplies audio to the decoder.
	input := make(chan []int16, 1)
	output := make(chan result, 1)
	go func() {
		text, err := s.decode(ctx, spec, filepath.Join(s.dir, spec.filename), input)
		output <- result{text, err}
		if err != nil {
			cancel()
		}
	}()
	var audio []int16
	var voicedSamples int
	var lastMeter time.Time
	limit := time.AfterFunc(120*time.Second, cancel)
	micErr := s.capture(ctx, rec.stop, func() {
		s.mu.Lock()
		changed := s.current == rec && s.state.Phase == "starting"
		if changed {
			s.setPhase("recording")
		}
		s.mu.Unlock()
		if changed {
			s.notify()
		}
	}, func(frame []int16) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if len(audio)+len(frame) > maxSamples {
			return errTooLong
		}
		audio = append(audio, frame...)
		level := volume(frame)
		if level > 0 {
			voicedSamples += len(frame)
		}
		if time.Since(lastMeter) >= 30*time.Millisecond {
			lastMeter = time.Now()
			bands := spectrum(frame)
			s.mu.Lock()
			changed := s.current == rec && s.state.Phase == "recording"
			if changed {
				s.state.Level = level
				s.state.Bands = bands
			}
			s.mu.Unlock()
			if changed {
				s.notify()
			}
		}
		return nil
	})
	timedOut := !limit.Stop()
	if micErr != nil || timedOut || len(audio) < sampleRate/4 || voicedSamples < sampleRate*8/100 {
		cancel()
		out := <-output
		if timedOut {
			return result{err: errTooLong}
		}
		if micErr != nil && !errors.Is(micErr, context.Canceled) {
			return result{err: micErr}
		}
		if out.err != nil && !errors.Is(out.err, context.Canceled) {
			return result{err: out.err}
		}
		return result{err: errNoSpeech}
	}
	if ctx.Err() == nil {
		input <- audio
	}
	timer := time.AfterFunc(90*time.Second, cancel)
	defer timer.Stop()
	out := <-output
	if errors.Is(out.err, context.Canceled) {
		out.err = errors.New("本地转写超时，请缩短录音后重试")
	}
	return out
}
