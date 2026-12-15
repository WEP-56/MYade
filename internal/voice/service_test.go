package voice

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"io"
	"math"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func until(t *testing.T, predicate func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for !predicate() {
		if time.Now().After(deadline) {
			t.Fatal("state did not settle")
		}
		time.Sleep(time.Millisecond)
	}
}

func tone(n int, hz float64) []int16 {
	frame := make([]int16, n)
	for i := range frame {
		frame[i] = int16(9000 * math.Sin(2*math.Pi*hz*float64(i)/sampleRate))
	}
	return frame
}

func TestRealLevels(t *testing.T) {
	quiet := make([]int16, 320)
	if volume(quiet) != 0 || spectrum(quiet) != [21]float64{} {
		t.Fatal("animated silence")
	}
	for _, i := range []int{1, 9, 18} {
		wave := tone(1600, 95*math.Pow(6000.0/95, float64(i)/20))
		if v := volume(wave); v <= 0 || v > 1 {
			t.Fatal("bad level", v)
		}
		b := spectrum(wave)
		for j, v := range b {
			if v < 0 || v > 1 || v > b[i] || math.IsNaN(v) {
				t.Fatalf("band %d; peak expected %d, %v", j, i, b)
			}
		}
	}
}

func inputFixture(frame []int16) captureFunc {
	return func(ctx context.Context, stop <-chan struct{}, ready func(), accept func([]int16) error) error {
		ready()
		if err := accept(frame); err != nil {
			return err
		}
		select {
		case <-stop:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}
func fakeSession(t *testing.T) *Service {
	t.Helper()
	s := New(t.TempDir(), nil)
	s.state.Models[0].Installed = true
	s.capture = inputFixture(tone(8000, 500))
	s.decode = func(ctx context.Context, _ modelSpec, _ string, pcm <-chan []int16) (string, error) {
		select {
		case frame := <-pcm:
			if len(frame) != 8000 {
				return "", errTranscribe
			}
			return "  不要推送 main  ", nil
		case <-ctx.Done():
			return "", ctx.Err()
		}
	}
	t.Cleanup(s.Close)
	return s
}

func TestHoldReleaseOnceAndNoStaleWrites(t *testing.T) {
	s := fakeSession(t)
	snapshot := s.Snapshot()
	snapshot.Models[0].Installed = false
	if err := s.Start("base"); err != nil {
		t.Fatal(err)
	}
	until(t, func() bool { return s.Snapshot().Level > 0 })
	if err := s.Start("base"); err == nil {
		t.Fatal("concurrent capture accepted")
	}
	if text, err := s.TakeResult(); text != "" || err != nil {
		t.Fatal("early result")
	}
	s.Stop()
	s.Stop()
	until(t, func() bool { return s.Snapshot().Phase == "idle" })
	if err := s.Start("base"); err == nil {
		t.Fatal("unconsumed result overwritten")
	}
	if text, err := s.TakeResult(); text != "不要推送 main" || err != nil {
		t.Fatalf("%q %v", text, err)
	}
	if text, err := s.TakeResult(); text != "" || err != nil {
		t.Fatal("duplicate result")
	}
	if err := s.Start("base"); err != nil {
		t.Fatal(err)
	}
	until(t, func() bool { return s.Snapshot().Level > 0 })
	s.Stop()
	until(t, func() bool { return s.Snapshot().Phase == "idle" })
	s.Cancel()
	if text, err := s.TakeResult(); text != "" || err != nil {
		t.Fatal("pending result after cancel")
	}
}

func TestCancelDuringDecoderAndRestart(t *testing.T) {
	s := fakeSession(t)
	old := s.decode
	sent := make(chan struct{})
	unblock := make(chan struct{})
	s.decode = func(ctx context.Context, m modelSpec, path string, ch <-chan []int16) (string, error) {
		text, err := old(ctx, m, path, ch)
		if err != nil {
			return "", err
		}
		close(sent)
		<-unblock
		return "late " + text, nil
	}
	if err := s.Start("base"); err != nil {
		t.Fatal(err)
	}
	until(t, func() bool { return s.Snapshot().Phase == "recording" })
	s.Stop()
	select {
	case <-sent:
	case <-time.After(time.Second):
		t.Fatal("worker not started")
	}
	s.Cancel()
	s.decode = old
	if err := s.Start("base"); err != nil {
		t.Fatal(err)
	}
	close(unblock)
	until(t, func() bool { return s.Snapshot().Level > 0 })
	if text, err := s.TakeResult(); text != "" || err != nil {
		t.Fatal("old session escaped")
	}
	s.Stop()
	until(t, func() bool { return s.Snapshot().Phase == "idle" })
	if text, err := s.TakeResult(); text != "不要推送 main" || err != nil {
		t.Fatalf("%q %v", text, err)
	}
}

func TestEmptyBrokenAndCancelled(t *testing.T) {
	for _, samples := range [][]int16{make([]int16, 8000), tone(600, 250)} {
		s := fakeSession(t)
		s.capture = inputFixture(samples)
		if err := s.Start("base"); err != nil {
			t.Fatal(err)
		}
		until(t, func() bool { return s.Snapshot().Phase == "recording" })
		s.Stop()
		until(t, func() bool { return s.Snapshot().Phase == "idle" })
		if text, err := s.TakeResult(); text != "" || !errors.Is(err, errNoSpeech) {
			t.Fatalf("%q %v", text, err)
		}
	}
	s := fakeSession(t)
	s.decode = func(context.Context, modelSpec, string, <-chan []int16) (string, error) { return "", errInvalidModel }
	if err := s.Start("base"); err != nil {
		t.Fatal(err)
	}
	until(t, func() bool { return s.Snapshot().Phase == "idle" })
	if text, err := s.TakeResult(); text != "" || !errors.Is(err, errInvalidModel) {
		t.Fatal(text, err)
	}
	if s.Snapshot().Models[0].Installed || s.Start("base") == nil {
		t.Fatal("damaged model still active")
	}
	s.Close()
	s.Close()
	if !errors.Is(s.Start("base"), errClosed) || !errors.Is(s.Download("base"), errClosed) {
		t.Fatal("reopened after close")
	}
}

func TestVerifiedAtomicInstall(t *testing.T) {
	dir := t.TempDir()
	payload := "model fixture"
	digest := sha256.Sum256([]byte(payload))
	spec := modelSpec{Model{ID: "test", Size: int64(len(payload))}, "model.bin", hex.EncodeToString(digest[:])}
	target := filepath.Join(dir, spec.filename)
	if err := os.WriteFile(target, []byte("existing"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, data := range []string{"unexpected!!!", payload[:9], payload + "X", payload} {
		fetch := func(_ context.Context, _ modelSpec, dst io.Writer) error {
			_, err := io.WriteString(dst, data)
			return err
		}
		err := install(t.Context(), dir, spec, fetch, func(int64) {})
		got, _ := os.ReadFile(target)
		if data == payload {
			if err != nil || string(got) != payload || verify(t.Context(), bytes.NewReader(got), spec) != nil {
				t.Fatal("valid install failed", err)
			}
		} else if err == nil || string(got) != "existing" || verify(t.Context(), strings.NewReader(data), spec) == nil {
			t.Fatal("accepted damaged file", data)
		}
		if list, _ := os.ReadDir(dir); len(list) != 1 {
			t.Fatal("leaked partial files")
		}
	}
	for _, url := range []string{"http://huggingface.co/a", "https://huggingface.co.example.com/a", "https://invalid.test/a", "https://user@hf.co/a"} {
		req, _ := http.NewRequest(http.MethodGet, url, nil)
		if checkRedirect(req, nil) == nil {
			t.Fatal("untrusted redirect", url)
		}
	}
	req, _ := http.NewRequest(http.MethodGet, "https://cas-bridge.xethub.hf.co/test", nil)
	if checkRedirect(req, nil) != nil {
		t.Fatal("expected Xet redirect")
	}
}

func TestDownloadLifecycle(t *testing.T) {
	dir := t.TempDir()
	s := New(dir, nil)
	defer s.Close()
	if _, err := os.Stat(s.dir); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("side effect on init")
	}
	if s.Start("base") == nil || s.Download("../../x") == nil || s.Remove("../../x") == nil {
		t.Fatal("unavailable model accepted")
	}
	s.fetch = func(ctx context.Context, _ modelSpec, w io.Writer) error {
		w.Write([]byte("part"))
		<-ctx.Done()
		return ctx.Err()
	}
	if err := s.Download("base"); err != nil {
		t.Fatal(err)
	}
	until(t, func() bool { return s.Snapshot().Downloaded == 4 })
	if s.Download("small") == nil || s.Remove("base") == nil {
		t.Fatal("concurrent model change")
	}
	s.CancelDownload()
	until(t, func() bool { return s.Snapshot().Downloading == "" })
	st := s.Snapshot()
	if st.DownloadError != "" || st.Models[0].Installed {
		t.Fatal(st)
	}
	if list, _ := os.ReadDir(s.dir); len(list) != 0 {
		t.Fatal("partial file after cancel")
	}
	s.fetch = func(context.Context, modelSpec, io.Writer) error { return errors.New("offline") }
	if err := s.Download("small"); err != nil {
		t.Fatal(err)
	}
	until(t, func() bool { return s.Snapshot().DownloadError == "offline" })
	if err := s.Remove("small"); err != nil || s.Snapshot().DownloadError != "" {
		t.Fatal(err)
	}
}

func TestWorkerProtocol(t *testing.T) {
	if os.Getenv("MYADE_TEST_VOICE_CHILD") == "1" {
		data, err := io.ReadAll(os.Stdin)
		if err != nil || !bytes.Equal(data, []byte{1, 0, 254, 255}) {
			os.Exit(2)
		}
		io.WriteString(os.Stdout, "仅回填")
		os.Exit(0)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestWorkerProtocol$")
	cmd.Env = append(os.Environ(), "MYADE_TEST_VOICE_CHILD=1")
	frames := make(chan []int16, 1)
	frames <- []int16{1, -2}
	if got, err := runDecoder(ctx, cmd, frames); got != "仅回填" || err != nil {
		t.Fatal(got, err)
	}
}

// Optional smoke test of a developer-built worker with a known local fixture.
// Does not access the microphone, go online, or require models in the repo.
func TestNativeWorkerFixture(t *testing.T) {
	worker, model, clip := os.Getenv("MYADE_VOICE_TEST_WORKER"), os.Getenv("MYADE_VOICE_TEST_MODEL"), os.Getenv("MYADE_VOICE_TEST_PCM")
	if worker == "" || model == "" || clip == "" {
		t.Skip("provide worker, model and 16 kHz mono s16le PCM for offline validation")
	}
	i := indexOf(os.Getenv("MYADE_VOICE_TEST_ID"))
	if i < 0 {
		t.Fatal("use base or small")
	}
	f, err := os.Open(model)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err = verify(t.Context(), f, catalog[i]); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(clip)
	if err != nil {
		t.Fatal(err)
	}
	frame := make([]int16, len(raw)/2)
	if err = binary.Read(bytes.NewReader(raw), binary.LittleEndian, frame); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, worker, model)
	input := make(chan []int16, 1)
	input <- frame
	text, err := runDecoder(ctx, cmd, input)
	if err != nil || text == "" {
		t.Fatal("expected recognized speech", err)
	}
	t.Logf("recognized %d UTF-8 bytes locally", len(text))
}

func TestUserInitiatedDownload(t *testing.T) {
	if os.Getenv("MYADE_VOICE_TEST_DOWNLOAD") != "base" {
		t.Skip("offline unless explicitly testing the official base download")
	}
	s := New(t.TempDir(), nil)
	defer s.Close()
	if err := s.Download("base"); err != nil {
		t.Fatal(err)
	}
	timeout := time.After(3 * time.Minute)
	for s.Snapshot().Downloading != "" {
		select {
		case <-timeout:
			t.Fatal("download timeout")
		case <-time.After(100 * time.Millisecond):
		}
	}
	if st := s.Snapshot(); !st.Models[0].Installed || st.DownloadError != "" {
		t.Fatal(st.DownloadError)
	}
	if err := s.Remove("base"); err != nil {
		t.Fatal(err)
	}
}
