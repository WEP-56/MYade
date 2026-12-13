package designhost

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestDesignToolReadinessAndSurface(t *testing.T) {
	root := t.TempDir()
	h := testHost(t, root)
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	wait := func() <-chan error {
		ch := make(chan error, 1)
		go func() { ch <- h.WaitDesignTools(ctx, root) }()
		return ch
	}
	other := t.TempDir()
	if err := h.WaitDesignTools(ctx, other); !errors.Is(err, errInactive) {
		t.Fatalf("other project wait: %v", err)
	}
	canceled, stop := context.WithCancel(ctx)
	stop()
	if err := h.WaitDesignTools(canceled, root); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancel: %v", err)
	}
	waiting := wait()
	h.SetProjects([]string{root, other}, other)
	if err := <-waiting; !errors.Is(err, errInactive) {
		t.Fatalf("stale scope: %v", err)
	}
	h.SetProjects([]string{root}, root)
	waiting = wait()
	registered := false
	h.opts.Registered = func(ready bool) { registered = ready }
	if _, err := h.toolRPC(ctx, "tools.register", json.RawMessage(`[{"name":"vetd_status","inputSchema":{"type":"object"}}]`)); err != nil {
		t.Fatal(err)
	}
	if err := <-waiting; err != nil || !registered {
		t.Fatalf("registration: %v", err)
	}
	id := h.DesignBinding(root)
	if id == "" || h.WaitDesignTools(ctx, root) != nil {
		t.Fatal("registered tools not available")
	}
	for _, surface := range []string{"dock", "gallery", "dock"} {
		if err := h.Surface(surface); err != nil {
			t.Fatal(err)
		}
		for {
			ev, err := h.toolRPC(ctx, "tools.next", nil)
			if err != nil {
				t.Fatal(err)
			}
			update := ev.(event)
			if update.Name == "$projects" {
				continue
			}
			if update.Name != "$surface" || string(update.Arguments) != `{"surface":"`+surface+`"}` || h.DesignBinding(root) != id {
				t.Fatalf("wrong surface %s: %+v", surface, update)
			}
			break
		}
	}
	if h.Surface("bad") == nil {
		t.Fatal("unknown surface accepted")
	}
	if err := h.Close(); err != nil {
		t.Fatal(err)
	}
	if err := h.WaitDesignTools(ctx, root); !errors.Is(err, errInactive) {
		t.Fatal("ready after close")
	}
}

func TestNativeDesignCreationReceipt(t *testing.T) {
	for _, seen := range []bool{false, true} {
		root := t.TempDir()
		h := testHost(t, root)
		ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
		defer cancel()
		out := make(chan error, 1)
		path := filepath.Join(root, "design.vetd")
		go func() {
			created, err := h.NewDesign(ctx, root)
			if err == nil && !same(path, created) {
				err = errors.New("wrong created path")
			}
			out <- err
		}()
		mustCall(t, h, "tools.register", []any{map[string]any{"name": "vetd_status", "inputSchema": map[string]any{"type": "object"}}})
		got, err := h.toolRPC(ctx, "tools.next", nil)
		if err != nil {
			t.Fatal(err)
		}
		ev := got.(event)
		if ev.Name != "$new" || ev.ID == "" || !same(ev.CWD, root) {
			t.Fatalf("bad event: %+v", ev)
		}
		if seen {
			if err := os.Mkdir(path, 0700); err != nil {
				t.Fatal(err)
			}
			mustCall(t, h, "active", map[string]string{"path": path, "cwd": root, "toolId": ev.ID})
		}
		mustCall(t, h, "tools.resolve", map[string]any{"id": ev.ID, "result": map[string]string{"cwd": root, "path": path}})
		if err := <-out; (err == nil) != seen {
			t.Fatalf("selection:%v: %v", seen, err)
		}
		if seen {
			if _, err := h.NewDesign(ctx, root); err == nil {
				t.Fatal("duplicated existing design")
			}
		}
	}
}
