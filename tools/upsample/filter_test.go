// SPDX-License-Identifier: GPL-2.0-only

package main

import (
	"math"
	"testing"
)

func db(x float64) float64 { return 20 * math.Log10(x) }

func TestResponse(t *testing.T) {
	for _, tc := range []struct {
		fs   float64
		l    int
		pass float64 // audio band edge
	}{{44100, 8, 20000}, {48000, 8, 20000}, {96000, 4, 20000}, {192000, 2, 20000}} {
		ph := designFilter(tc.l)
		for f := 100.0; f <= tc.pass; f += 400 {
			if r := db(response(ph, tc.fs, f)); math.Abs(r) > 0.01 {
				t.Errorf("fs %v l %d: %.0f Hz is %.4f dB", tc.fs, tc.l, f, r)
			}
		}
		for f := tc.fs - tc.pass; f < tc.fs*float64(tc.l)/2; f += 500 {
			if r := db(response(ph, tc.fs, f)); r > -110 {
				t.Errorf("fs %v l %d: image at %.0f Hz only %.1f dB down", tc.fs, tc.l, f, r)
			}
		}
	}
}

func TestSine(t *testing.T) {
	const l, fs, f = 8, 44100.0, 1000.0
	u := newUpsampler(designFilter(l))
	var out [l]float64
	var peak float64
	for n := 0; n < 4000; n++ {
		u.push(math.Sin(2*math.Pi*f*float64(n)/fs), out[:])
		if n > 1000 {
			for _, v := range out {
				peak = math.Max(peak, math.Abs(v))
			}
		}
	}
	if math.Abs(db(peak)) > 0.01 {
		t.Errorf("1 kHz peak %.5f", peak)
	}
}
