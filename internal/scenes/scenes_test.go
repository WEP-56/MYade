package scenes

import (
	"bytes"
	"testing"
	"time"
)

func TestAllScenePacks(t *testing.T) {
	seen := map[string]bool{}
	files, err := art.ReadDir("art")
	if err != nil || len(files) != len(Catalog) {
		t.Fatal(len(files), err)
	}
	for _, s := range Catalog {
		if seen[s.ID] || seen[s.Name] {
			t.Fatal("duplicate scene", s.ID)
		}
		seen[s.ID], seen[s.Name] = true, true
		c, err := Load(s.ID)
		if err != nil {
			t.Fatal(s.ID, err)
		}
		if bytes.Equal(c.Cells[:Width*Height], c.Cells[len(c.Cells)-Width*Height:]) {
			t.Fatal("static pack", s.ID)
		}
		if Select(s.ID, time.Now(), false) != s.ID {
			t.Fatal("fixed", s.ID)
		}
	}
	if _, err := Load("../invalid"); err == nil {
		t.Fatal("invalid path")
	}
	if Select(Off, time.Now(), true) != "" {
		t.Fatal("disabled scene")
	}
}
func TestLocalSelection(t *testing.T) {
	seen := map[string]bool{}
	at := time.Date(2026, 1, 1, 0, 0, 0, 0, time.FixedZone("local", 8*3600))
	for d := 0; d < 730; d++ {
		for _, dark := range []bool{true, false} {
			for _, h := range []int{6, 13, 18, 23} {
				now := at.Add(time.Hour * time.Duration(h))
				id := Select("", now, dark)
				if id == "" || !suited(id, dark) || id != Select("unknown", now.Add(50*time.Minute), dark) || Name(id) == "" {
					t.Fatal("unstable period", now, id)
				}
				seen[id] = true
				for _, s := range Catalog {
					if s.ID == id && s.period != 0 && s.period&periodAt(h) == 0 {
						t.Fatal("invalid slot", now, id)
					}
				}
			}
		}
		at = at.AddDate(0, 0, 1)
	}
	for _, s := range Catalog {
		if !seen[s.ID] {
			t.Errorf("unreachable %s", s.ID)
		}
	}
}
