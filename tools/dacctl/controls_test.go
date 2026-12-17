// SPDX-License-Identifier: GPL-2.0-only

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSettingsFromContents(t *testing.T) {
	data, err := os.ReadFile("testdata/contents.txt")
	if err != nil {
		t.Fatal(err)
	}
	all := parseContents(string(data))
	n := 0
	for _, g := range groups(all) {
		n += len(g.Fields)
	}
	if n != len(tunable) {
		t.Fatalf("%d of %d settings found", n, len(tunable))
	}
	if c := all["GPIO2 Function"]; c.value != "1" || len(c.items) != 8 {
		t.Fatalf("got %+v", c)
	}
}

// Every shipped filter must be recognised from the coefficients it loads.
func TestLoadedFilter(t *testing.T) {
	paths, _ := filepath.Glob("../../filters/*.sh")
	if len(paths) == 0 {
		t.Fatal("no filters")
	}
	for _, p := range paths {
		script, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		all := map[string]control{}
		for _, m := range coefficients.FindAllStringSubmatch(string(script), -1) {
			name := "Custom Filter Stage " + m[1] + " Coefficients"
			// the control reads back at full size, zero filled
			size := map[string]int{"1": 384, "2": 48}[m[1]]
			value := m[2] + strings.Repeat(",0x00", size-strings.Count(m[2], ",")-1)
			all[name] = control{value: value}
		}
		want := strings.TrimSuffix(filepath.Base(p), ".sh")
		if got := loadedFilter("../../filters", all); !strings.Contains(got, want) {
			t.Errorf("%s recognised as %s", want, got)
		}
	}
	if got := loadedFilter("../../filters", nil); got != "none" {
		t.Errorf("empty RAM reported as %s", got)
	}
}

// Captured from a board with apodizing-44 loaded.
func TestLoadedFilterOnBoard(t *testing.T) {
	data, err := os.ReadFile("testdata/contents.txt")
	if err != nil {
		t.Fatal(err)
	}
	if got := loadedFilter("../../filters", parseContents(string(data))); got != "apodizing-44" {
		t.Fatalf("got %s", got)
	}
}

func TestStream(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hw_params")
	for text, want := range map[string]string{
		"closed\n": "nothing",
		"format: S32_LE\nrate: 48000 (48000/1)\n": "S32_LE at 48000 Hz",
	} {
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		if got := stream(path); got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}
