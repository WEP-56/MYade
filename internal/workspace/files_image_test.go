package workspace

import (
	"bytes"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func TestReadRasterByHeaderConfinedAndBounded(t *testing.T) {
	root := t.TempDir()
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 8, 4))); err != nil {
		t.Fatal(err)
	}
	write := func(name string, b []byte) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, name), b, 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("asset.dat", buf.Bytes())
	doc, err := Read(root, "asset.dat")
	if err != nil || doc.MIME != "image/png" || !bytes.Equal(doc.Raster, buf.Bytes()) || doc.Text != "" {
		t.Fatal("wrong raster result", doc, err)
	}
	write("forged.png", []byte("<svg></svg>"))
	write("original.svg", []byte("<svg></svg>"))
	if doc, err := Read(root, "original.svg"); err != nil || doc.Raster != nil || doc.Text != "<svg></svg>" {
		t.Fatal("SVG must remain plain source")
	}
	write("large.txt", []byte("text"))
	if err := os.Truncate(filepath.Join(root, "large.txt"), PreviewLimit+1); err != nil {
		t.Fatal(err)
	}
	if err := os.Truncate(filepath.Join(root, "asset.dat"), PreviewLimit+1); err != nil {
		t.Fatal(err)
	}
	if doc, err := Read(root, "asset.dat"); err != nil || len(doc.Raster) != PreviewLimit+1 {
		t.Fatal("raster incorrectly used text limit", err)
	}
	if err := os.Truncate(filepath.Join(root, "asset.dat"), ImagePreviewLimit+1); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"asset.dat", "forged.png", "large.txt", "https://example.org/image.png", "../escape.png"} {
		if _, err := Read(root, name); err == nil {
			t.Errorf("unexpected preview for %s", name)
		}
	}
	outside := filepath.Join(t.TempDir(), "image.png")
	if err := os.WriteFile(outside, buf.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "link.png")); err == nil {
		if _, err := Read(root, "link.png"); err == nil {
			t.Fatal("raster escaped workspace")
		}
	}
}
