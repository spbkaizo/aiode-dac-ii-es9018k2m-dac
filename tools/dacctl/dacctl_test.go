// SPDX-License-Identifier: GPL-2.0-only

package main

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

type fake struct {
	values map[string]string
	calls  []string
}

func (f *fake) cardName() string { return "testcard" }

func (f *fake) get(c string) (string, error) {
	v, ok := f.values[c]
	if !ok {
		return "", errors.New("no such control")
	}
	return v, nil
}

func (f *fake) set(c, v string) error {
	f.values[c] = v
	f.calls = append(f.calls, c+"="+v)
	return nil
}

func (f *fake) contents() (string, error) {
	data, err := os.ReadFile("testdata/contents.txt")
	return string(data), err
}

func (f *fake) simple(args ...string) (string, error) {
	f.calls = append(f.calls, strings.Join(args, " "))
	return "  Front Left: Playback 219 [86%] [-18.00dB] [on]\n  Front Right: Playback 219 [86%] [-18.00dB] [on]\n", nil
}

func newApp(t *testing.T) (app, *fake, *bytes.Buffer) {
	t.Helper()
	dir := t.TempDir()
	script := "#!/bin/sh\necho \"$CARD\" > \"$(dirname \"$0\")/ran\"\n"
	if err := os.WriteFile(filepath.Join(dir, "sharp-44.sh"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	f := &fake{values: map[string]string{"Custom Filter Switch": "off"}}
	out := &bytes.Buffer{}
	return app{mixer: f, filterDir: dir, config: filepath.Join(dir, "conf"), in: strings.NewReader(""), out: out}, f, out
}

func TestParseValue(t *testing.T) {
	out := "numid=3,iface=MIXER,name='DAC Locked'\n  ; type=BOOLEAN,access=r-------\n  : values=on\n"
	if v, err := parseValue(out); err != nil || v != "on" {
		t.Fatalf("got %q, %v", v, err)
	}
	if _, err := parseValue("nothing"); err == nil {
		t.Fatal("want an error")
	}
}

func TestVolume(t *testing.T) {
	a, f, out := newApp(t)
	if err := a.run([]string{"volume", "-18"}); err != nil {
		t.Fatal(err)
	}
	if f.calls[0] != "-q -- sset Digital -18.0dB" || strings.TrimSpace(out.String()) != "-18.00 dB" {
		t.Fatalf("calls %q, output %q", f.calls, out)
	}
	for _, bad := range []string{"3", "-200", "NaN", "loud"} {
		if a.run([]string{"volume", bad}) == nil {
			t.Errorf("volume %s accepted", bad)
		}
	}
}

func TestLoad(t *testing.T) {
	a, _, _ := newApp(t)
	if err := a.load("sharp-44"); err != nil {
		t.Fatal(err)
	}
	ran, err := os.ReadFile(filepath.Join(a.filterDir, "ran"))
	if err != nil || strings.TrimSpace(string(ran)) != "testcard" {
		t.Fatalf("script saw card %q, %v", ran, err)
	}
	for _, bad := range []string{"missing", "../sharp-44", ""} {
		if a.load(bad) == nil {
			t.Errorf("filter %q accepted", bad)
		}
	}
}

func TestRestore(t *testing.T) {
	a, _, out := newApp(t)
	if err := a.restore(0); err != nil || !strings.Contains(out.String(), "no filter") {
		t.Fatalf("without a config: %v, %q", err, out)
	}
	if err := os.WriteFile(a.config, []byte("# comment\nfilter = sharp-44 # why\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	if err := a.restore(0); err != nil || !strings.Contains(out.String(), "loaded sharp-44") {
		t.Fatalf("with a config: %v, %q", err, out)
	}
}

func TestRestoreSettings(t *testing.T) {
	a, f, out := newApp(t)
	conf := "volume = -30\nset DPLL Bandwidth = 3\nset THD 2nd Harmonic Coefficient = -40\nset Digital Playback Volume = 255,255\nset No Such Thing = 1\nset DSP Filter Shape = 9\nfilter = sharp-44\n"
	if err := os.WriteFile(a.config, []byte(conf), 0o644); err != nil {
		t.Fatal(err)
	}
	err := a.restore(0)
	if err == nil {
		t.Fatal("bad lines went unreported")
	}
	for _, bad := range []string{"Digital Playback Volume", "No Such Thing", "DSP Filter Shape"} {
		if !strings.Contains(err.Error(), bad) {
			t.Errorf("no complaint about %s: %v", bad, err)
		}
	}
	got := strings.Join(f.calls, ",")
	for _, want := range []string{"DPLL Bandwidth=3", "THD 2nd Harmonic Coefficient=-40", "sset Digital -30.0dB"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in %s", want, got)
		}
	}
	if strings.Contains(got, "Digital Playback Volume=") || strings.Contains(got, "No Such Thing") {
		t.Errorf("refused setting applied: %s", got)
	}
	if !strings.Contains(out.String(), "loaded sharp-44") {
		t.Errorf("filter skipped after bad lines: %q", out)
	}
}

func TestABRestoresSwitch(t *testing.T) {
	a, f, _ := newApp(t)
	a.in = strings.NewReader("\n\nq\n")
	if err := a.ab("sharp-44"); err != nil {
		t.Fatal(err)
	}
	want := "Custom Filter Switch=off,Custom Filter Switch=on,Custom Filter Switch=off"
	if got := strings.Join(f.calls, ","); got != want {
		t.Fatalf("calls %s", got)
	}
}

func TestPresets(t *testing.T) {
	controls := func(name string) map[string]bool {
		m := map[string]bool{}
		for _, s := range presets[name] {
			m[s.control] = true
		}
		return m
	}
	if v, d := controls("vendor"), controls("default"); !reflect.DeepEqual(v, d) {
		t.Fatalf("presets set different controls: %v and %v", v, d)
	}
	a, f, _ := newApp(t)
	if err := a.run([]string{"preset", "vendor"}); err != nil {
		t.Fatal(err)
	}
	if f.values["THD 2nd Harmonic Coefficient"] != "272" || f.values["DSP Filter Shape"] != "2" {
		t.Fatalf("values %v", f.values)
	}
	for _, bad := range [][]string{{"preset"}, {"preset", "loud"}} {
		if a.run(bad) != errUsage {
			t.Errorf("%v accepted", bad)
		}
	}
}

func TestTone(t *testing.T) {
	spec, err := parseTone([]string{"-db", "-6", "-seconds", "1"})
	if err != nil {
		t.Fatal(err)
	}
	var b bytes.Buffer
	if err := spec.write(&b); err != nil {
		t.Fatal(err)
	}
	if b.Len() != 44100*8 {
		t.Fatalf("length %d", b.Len())
	}
	peak := 0.0
	for i := 0; i < b.Len(); i += 4 {
		peak = math.Max(peak, math.Abs(float64(int32(binary.LittleEndian.Uint32(b.Bytes()[i:])))))
	}
	if db := 20 * math.Log10(peak/math.MaxInt32); math.Abs(db+6) > 0.01 {
		t.Fatalf("peak %.3f dBFS", db)
	}
	for _, bad := range [][]string{{"-db", "1"}, {"-freq", "30000"}, {"-rate", "1"}, {"-seconds", "0"}} {
		if _, err := parseTone(bad); err == nil {
			t.Errorf("%v accepted", bad)
		}
	}
}

func event(kind, code uint16, value int32) []byte {
	b := make([]byte, eventSize)
	binary.NativeEndian.PutUint16(b[timevalSize:], kind)
	binary.NativeEndian.PutUint16(b[timevalSize+2:], code)
	binary.NativeEndian.PutUint32(b[timevalSize+4:], uint32(value))
	return b
}

func TestIREvents(t *testing.T) {
	a, f, _ := newApp(t)
	var in bytes.Buffer
	in.Write(event(evKey, keyVolumeUp, keyPressed))
	in.Write(event(evKey, keyVolumeUp, 0)) // release
	in.Write(event(evKey, keyVolumeDown, keyRepeat))
	in.Write(event(evKey, keyMute, keyPressed))
	in.Write(event(evKey, keyMute, keyRepeat)) // held mute must not flap
	in.Write(event(4, 4, 7))                   // scancode
	if err := a.handleEvents(&in, 2); err != io.EOF {
		t.Fatal(err)
	}
	want := "-q sset Digital 2.0dB+,-q sset Digital 2.0dB-,-q sset Digital toggle"
	if got := strings.Join(f.calls, ","); got != want {
		t.Fatalf("calls %s", got)
	}
}

func TestFindReceiver(t *testing.T) {
	sys := t.TempDir()
	for rc, drv := range map[string]string{"rc0/input0/event3": "cec", "rc1/input1/event0": "gpio_ir_recv"} {
		full := filepath.Join(sys, "class/rc", rc)
		if err := os.MkdirAll(full, 0o755); err != nil {
			t.Fatal(err)
		}
		name := filepath.Join(sys, "class/rc", strings.Split(rc, "/")[0], "uevent")
		if err := os.WriteFile(name, []byte("DRV_NAME="+drv+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if d, err := findReceiver(sys); err != nil || d != "/dev/input/event0" {
		t.Fatalf("got %q, %v", d, err)
	}
}
