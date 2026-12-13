package mediastore

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"myade/internal/agent"
)

func sampleImage(t *testing.T) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 4, 5))); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func put(t *testing.T, path string, data []byte) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestCodexGeneratedPaths(t *testing.T) {
	home, cwd := t.TempDir(), t.TempDir()
	t.Setenv("CODEX_HOME", home)
	pngData := sampleImage(t)
	within := put(t, filepath.Join(home, "generated_images", "my-thread", "output.png"), pngData)
	project := put(t, filepath.Join(cwd, "generated_images", "image.png"), pngData)
	other := put(t, filepath.Join(home, "generated_images", "other", "output.png"), pngData)
	external := put(t, filepath.Join(cwd, "ordinary.png"), pngData)
	wrong := put(t, filepath.Join(cwd, "generated_images", "not.gif"), pngData)
	store := New(t.TempDir())
	for _, tc := range []struct {
		path, thread, provider string
		ok                     bool
	}{
		{within, "my-thread", agent.Codex, true},
		{project, "my-thread", agent.Codex, true},
		{other, "my-thread", agent.Codex, false},
		{external, "my-thread", agent.Codex, false},
		{within, "../my-thread", agent.Codex, false},
		{project, "my-thread", "pi", false},
		{wrong, "my-thread", agent.Codex, false},
		{"https://example.invalid/f.png", "my-thread", agent.Codex, false},
		{filepath.Dir(within) + "/../my-thread/output.png", "my-thread", agent.Codex, false},
	} {
		turn := Turn{Store: store, Provider: tc.provider, Cwd: cwd}
		media := agent.Media{ID: "opaque", Kind: "image", Path: tc.path, ThreadID: tc.thread}
		a, note := turn.Receive(&media)
		if (a != nil) != tc.ok || (note == "") != tc.ok {
			t.Fatalf("%+v gave %v %q", tc, a, note)
		}
		if a != nil {
			raw, err := store.Read(*a)
			if err != nil || a.Path == tc.path || !bytes.Equal(raw, pngData) {
				t.Fatal("not independently materialized", err)
			}
			if duplicate, notice := turn.Receive(&media); duplicate != nil || notice != "" {
				t.Fatal("duplicate result")
			}
			fake := *a
			fake.Path = external
			if _, err := store.Read(fake); err == nil {
				t.Fatal("trusted tampered attachment path")
			}
			store.Remove(fake)
			if _, err := os.Stat(external); err != nil {
				t.Fatal("deleted external file", err)
			}
			tampered := bytes.Clone(pngData)
			tampered[len(tampered)-1] ^= 1
			put(t, a.Path, tampered)
			if _, err := store.Read(*a); err == nil {
				t.Fatal("accepted modified payload")
			}
		}
	}
	store.Close()
	for _, src := range []string{within, project, other, external, wrong} {
		if _, err := os.Stat(src); err != nil {
			t.Fatal("cleanup touched source", err)
		}
	}
}

func TestRefuseLinkedMediaPaths(t *testing.T) {
	home, cwd, managed := t.TempDir(), t.TempDir(), t.TempDir()
	t.Setenv("CODEX_HOME", home)
	link := func(old, new string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(new), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(old, new); err != nil {
			t.Skip("symlink creation unavailable:", err)
		}
	}
	picture := sampleImage(t)
	source := put(t, filepath.Join(t.TempDir(), "a.png"), picture)
	link(source, filepath.Join(cwd, "generated_images", "a.png"))
	link(filepath.Dir(source), filepath.Join(home, "generated_images", "mine"))
	for _, path := range []string{filepath.Join(cwd, "generated_images", "a.png"), filepath.Join(home, "generated_images", "mine", "a.png")} {
		if _, err := codexImage(cwd, &agent.Media{ThreadID: "mine", Path: path}); err == nil {
			t.Fatalf("followed link at %s", path)
		}
	}
	link(filepath.Dir(source), filepath.Join(managed, "attachments"))
	turn := Turn{Store: New(managed)}
	if a, note := turn.Receive(&agent.Media{ID: "one", Kind: "image", Data: picture}); a != nil || note == "" {
		t.Fatal("wrote through linked attachment directory")
	}
}

func TestMediaAdmission(t *testing.T) {
	picture := sampleImage(t)
	for _, tc := range []agent.Media{
		{Kind: "image", Data: []byte("<svg></svg>")},
		{Kind: "video", MIME: "video/mp4", Data: picture},
		{Kind: "image", MIME: "image/webp", Data: picture},
		{Kind: "video", Data: []byte("https://example.invalid/clip.mp4")},
	} {
		turn := Turn{Store: New(t.TempDir())}
		tc.ID = "one"
		if got, note := turn.Receive(&tc); got != nil || note == "" {
			t.Fatal("invalid output admitted", got)
		}
	}
	turn := Turn{Store: New(t.TempDir()), total: agent.MaxTurnOutputBytes - 1}
	if a, note := turn.Receive(&agent.Media{ID: "one", Kind: "image", Data: picture}); a != nil || note == "" || !turn.full {
		t.Fatal("turn budget ignored")
	}
}

func TestVideoContainers(t *testing.T) {
	box := func(name string, b []byte) []byte {
		raw := binary.BigEndian.AppendUint32(nil, uint32(len(b)+8))
		raw = append(raw, name...)
		return append(raw, b...)
	}
	ftyp := box("ftyp", []byte("isom0000mp41"))
	track := box("trak", box("mdia", box("hdlr", []byte("00000000vide"))))
	mp4 := bytes.Join([][]byte{ftyp, box("moov", track), box("mdat", []byte("synthetic"))}, nil)
	webm := []byte{
		0x1a, 0x45, 0xdf, 0xa3, 0x87, 0x42, 0x82, 0x84, 'w', 'e', 'b', 'm',
		0x18, 0x53, 0x80, 0x67, 0xff,
		0x16, 0x54, 0xae, 0x6b, 0x85, 0xae, 0x83, 0x83, 0x81, 1,
		0x1f, 0x43, 0xb6, 0x75, 0x81, 0,
	}
	for mime, raw := range map[string][]byte{"video/mp4": mp4, "video/webm": webm} {
		turn := Turn{Store: New(t.TempDir())}
		a, note := turn.Receive(&agent.Media{ID: "one", Kind: "video", MIME: mime, Data: raw})
		if a == nil || note != "" || a.MIME != mime || filepath.Ext(a.Path) != extension(mime) {
			t.Fatalf("%s: %v, %s", mime, a, note)
		}
		if got, err := turn.Store.Read(*a); err != nil || !bytes.Equal(got, raw) {
			t.Fatal(err)
		}
		for i := 0; i < len(raw); i++ {
			if _, err := Inspect(raw[:i]); err == nil {
				t.Fatalf("accepted %s prefix of length %d", mime, i)
			}
		}
	}
	if _, err := Inspect(bytes.Replace(mp4, []byte("vide"), []byte("soun"), 1)); err == nil {
		t.Fatal("accepted sound-only file")
	}
}
