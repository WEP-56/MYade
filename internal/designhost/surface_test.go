package designhost

import (
	"context"
	"encoding/json"
	"errors"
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
