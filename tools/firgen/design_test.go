// SPDX-License-Identifier: GPL-2.0-only

package main

import (
	"math"
	"testing"
)

func db(x float64) float64 { return 20 * math.Log10(x+1e-15) }

func byName(t *testing.T, fs float64, name string) filter {
	for _, f := range designs(fs) {
		if f.Name == name {
			return f
		}
	}
	t.Fatalf("no filter %s", name)
	return filter{}
}

func TestSizes(t *testing.T) {
	for _, fs := range []float64{44100, 48000} {
		for _, f := range designs(fs) {
			if len(f.Stage1) != stage1Taps || len(f.Stage2) != stage2Store {
				t.Errorf("%s: %d and %d coefficients", f.Name, len(f.Stage1), len(f.Stage2))
			}
			var s1, s2 float64
			for _, v := range f.Stage1 {
				s1 += v
			}
			for i, v := range f.Stage2 {
				s2 += v
				if i < stage2Store { // each stored value appears twice in the mirror
					s2 += v
				}
			}
			s2 -= 0 // 28 taps = 14 values, each twice, already counted above
			s2 /= 2
			if math.Abs(s1-2) > 1e-9 {
				t.Errorf("%s: stage 1 sums to %v", f.Name, s1)
			}
			if math.Abs(s2*2-4) > 1e-9 && f.Name != "nos" {
				t.Errorf("%s: stage 2 sums to %v", f.Name, s2*2)
			}
		}
	}
}

func TestLinearPhaseAndPassband(t *testing.T) {
	for _, name := range []string{"apodizing", "sharp"} {
		f := byName(t, 44100, name)
		for i := 0; i < stage1Taps/2; i++ {
			if math.Abs(f.Stage1[i]-f.Stage1[stage1Taps-1-i]) > 1e-12 {
				t.Fatalf("%s: stage 1 not symmetric at %d", name, i)
			}
		}
		for fr := 100.0; fr <= 18000; fr += 250 {
			if r := db(response(f, 44100, fr)); math.Abs(r) > 0.05 {
				t.Errorf("%s: %.0f Hz is %.3f dB", name, fr, r)
			}
		}
		for fr := 24100.0; fr <= 108000; fr += 500 { // images of stage 1 and 2
			if r := db(response(f, 44100, fr)); r > -45 {
				t.Errorf("%s: image at %.0f Hz only %.1f dB down", name, fr, r)
			}
		}
	}
	if r := db(response(byName(t, 44100, "apodizing"), 44100, 22050)); r > -80 {
		t.Errorf("apodizing 22.05 kHz %.1f dB", r)
	}
}

func TestMinimumPhase(t *testing.T) {
	f := byName(t, 44100, "minphase")
	peak, total, early := 0, 0.0, 0.0
	for i, v := range f.Stage1 {
		total += v * v
		if i < 16 {
			early += v * v
		}
		if math.Abs(v) > math.Abs(f.Stage1[peak]) {
			peak = i
		}
	}
	if peak > 6 || early/total < 0.95 {
		t.Errorf("not minimum phase: peak at %d, %.3f of energy in the first 16 taps", peak, early/total)
	}
	for _, v := range f.Stage1[63:] {
		if v != 0 {
			t.Fatal("taps beyond the filter length are not zero")
		}
	}
	long := minimumPhase(kaiserLowpass(63, 18500, 88200, 4.0, 2), 4096, 2)
	var tail, all float64
	for i, v := range long {
		all += v * v
		if i >= 63 {
			tail += v * v
		}
	}
	if tail/all > 1e-6 {
		t.Errorf("truncating to 63 taps loses %.2e of the energy", tail/all)
	}
	if r := db(response(f, 44100, 22050)); r > -40 {
		t.Errorf("22.05 kHz only %.1f dB down", r)
	}
}

func TestNOS(t *testing.T) {
	f := byName(t, 44100, "nos")
	// An 8-sample hold: sinc droop of about 3.2 dB at 20 kHz.
	if r := db(response(f, 44100, 20000)); r > -3.0 || r < -3.4 {
		t.Errorf("NOS droop at 20 kHz is %.2f dB", r)
	}
	if r := db(response(f, 44100, 100)); math.Abs(r) > 0.01 {
		t.Errorf("NOS gain at 100 Hz is %.3f dB", r)
	}
}

func TestQuantize(t *testing.T) {
	for _, f := range designs(44100) {
		for _, g := range []float64{1, 0.5, 4} {
			for _, v := range append(quantize(f.Stage1, g), quantize(f.Stage2, g)...) {
				if v > full24 || v < -full24-1 {
					t.Fatalf("%s: %d outside 24 bits", f.Name, v)
				}
			}
		}
	}
	b := bytes24([]int32{0x123456, -1})
	want := []byte{0x56, 0x34, 0x12, 0xff, 0xff, 0xff}
	for i := range want {
		if b[i] != want[i] {
			t.Fatalf("bytes %x, want %x", b, want)
		}
	}
}
