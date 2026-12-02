// SPDX-License-Identifier: GPL-2.0-only

package main

import (
	"math"
	"math/cmplx"
)

// The ES9018K2M datasheet does not give the scaling of the custom filter
// coefficients or how the 8x upsampling is split, so this file works to these
// assumptions, to be confirmed on the board (see docs/filters.md):
//
//	A1. Stage 1 doubles the rate (Fs to 2Fs) with 128 taps, stored in full,
//	    not mirrored: the datasheet says only stage 2 is restricted to linear
//	    phase because of its symmetry. Stage 2 quadruples it (2Fs to 8Fs) with
//	    27 or 28 taps, stored as the first 14 and mirrored about the 14th.
//	A2. A coefficient is signed 24-bit, 0x7FFFFF = 1.0. A tap list that sums
//	    to the interpolation factor (2 or 4) has unity gain; the gain option
//	    scales both stages.
//	A3. Stage 1 index 0 is the first (oldest) impulse response sample.
const (
	stage1Taps  = 128
	stage2Store = 14 // stored values; the filter is 27 or 28 taps
	stage2Taps  = 28 // even (cosine-symmetric) variant
	full24      = 0x7FFFFF
)

func bessel0(x float64) float64 {
	sum, term := 1.0, 1.0
	for k := 1; k < 80; k++ {
		term *= (x / (2 * float64(k))) * (x / (2 * float64(k)))
		sum += term
		if term < 1e-18*sum {
			break
		}
	}
	return sum
}

// kaiserLowpass returns n taps of a Kaiser-windowed sinc lowpass with cutoff
// fc at sample rate fs, symmetric about (n-1)/2, summing to factor.
func kaiserLowpass(n int, fc, fs, beta, factor float64) []float64 {
	h := make([]float64, n)
	centre := float64(n-1) / 2
	i0b := bessel0(beta)
	var sum float64
	for i := range h {
		t := float64(i) - centre
		var s float64
		if t == 0 {
			s = 2 * fc / fs
		} else {
			s = math.Sin(2*math.Pi*fc*t/fs) / (math.Pi * t)
		}
		r := t / (centre + 0.5)
		w := bessel0(beta*math.Sqrt(math.Max(0, 1-r*r))) / i0b
		h[i] = s * w
		sum += h[i]
	}
	for i := range h {
		h[i] *= factor / sum
	}
	return h
}

func fft(x []complex128, inverse bool) {
	n := len(x)
	for i, j := 1, 0; i < n; i++ {
		bit := n >> 1
		for ; j&bit != 0; bit >>= 1 {
			j ^= bit
		}
		j ^= bit
		if i < j {
			x[i], x[j] = x[j], x[i]
		}
	}
	for l := 2; l <= n; l <<= 1 {
		ang := 2 * math.Pi / float64(l)
		if !inverse {
			ang = -ang
		}
		wl := cmplx.Rect(1, ang)
		for i := 0; i < n; i += l {
			w := complex(1, 0)
			for k := 0; k < l/2; k++ {
				u, v := x[i+k], x[i+k+l/2]*w
				x[i+k], x[i+k+l/2] = u+v, u-v
				w *= wl
			}
		}
	}
	if inverse {
		for i := range x {
			x[i] /= complex(float64(n), 0)
		}
	}
}

// minimumPhase returns the minimum-phase filter with the magnitude response of
// the linear-phase prototype p, truncated to n taps and rescaled to sum to factor.
func minimumPhase(p []float64, n int, factor float64) []float64 {
	const size = 1 << 14
	x := make([]complex128, size)
	for i, v := range p {
		x[i] = complex(v, 0)
	}
	fft(x, false)
	for i := range x {
		m := cmplx.Abs(x[i])
		if m < 1e-6 { // -120 dB floor keeps the cepstrum finite
			m = 1e-6
		}
		x[i] = complex(math.Log(m), 0)
	}
	fft(x, true) // real cepstrum
	for i := 1; i < size/2; i++ {
		x[i] *= 2
	}
	for i := size/2 + 1; i < size; i++ {
		x[i] = 0
	}
	fft(x, false)
	for i := range x {
		x[i] = cmplx.Exp(x[i])
	}
	fft(x, true)
	h := make([]float64, n)
	var sum float64
	for i := range h {
		h[i] = real(x[i])
		sum += h[i]
	}
	for i := range h {
		h[i] *= factor / sum
	}
	return h
}

// A filter is a stage 1 impulse response (stage1Taps long, rate 2Fs) and the
// first stage2Store taps of a stage 2 response (rate 8Fs, mirrored).
type filter struct {
	Name   string
	About  string
	Stage1 []float64
	Stage2 []float64 // stage2Store values, even (28 tap) variant
}

// stage2Linear is the 4x image-rejection stage shared by the linear designs.
func stage2Linear(fs float64) []float64 {
	h := kaiserLowpass(stage2Taps, fs, 8*fs, 5.0, 4)
	return h[:stage2Store]
}

func pad(h []float64) []float64 {
	out := make([]float64, stage1Taps)
	copy(out, h)
	return out
}

// designs builds all four filters for input rate family fs (44100 or 48000).
func designs(fs float64) []filter {
	f2 := 2 * fs
	nos1 := make([]float64, stage1Taps)
	nos1[0], nos1[1] = 1, 1 // 2x zero-order hold
	nos2 := make([]float64, stage2Store)
	nos2[12], nos2[13] = 1, 1 // with the mirror: four taps of 1, a 4x hold

	slowProto := kaiserLowpass(63, 18500, f2, 4.0, 2)
	return []filter{
		{"apodizing", "Linear phase. Half-point near 20 kHz, so the images above 22 kHz are gone.",
			kaiserLowpass(stage1Taps, 20000, f2, 8.0, 2), stage2Linear(fs)},
		{"sharp", "Linear phase. Flat to about 20 kHz, cutoff at half the input rate, strong stopband.",
			kaiserLowpass(stage1Taps, fs/2, f2, 9.0, 2), stage2Linear(fs)},
		{"minphase", "Minimum phase (no pre-ringing), slow roll-off. Stage 2 stays linear phase.",
			pad(minimumPhase(slowProto, 63, 2)), stage2Linear(fs)},
		{"nos", "Zero-order hold: no interpolation filter, so images are left in. For comparison.",
			nos1, nos2},
	}
}

// response is the predicted magnitude, normalised so the passband is 0 dB, of
// the two stages cascaded, at frequency f for input rate fs.
func response(fl filter, fs, f float64) float64 {
	h1 := 0 + 0i
	for n, c := range fl.Stage1 {
		h1 += complex(c, 0) * cmplx.Rect(1, -2*math.Pi*f*float64(n)/(2*fs))
	}
	var h2 complex128
	for n := 0; n < stage2Taps; n++ {
		i := n
		if n >= stage2Store {
			i = stage2Taps - 1 - n
		}
		h2 += complex(fl.Stage2[i], 0) * cmplx.Rect(1, -2*math.Pi*f*float64(n)/(8*fs))
	}
	return cmplx.Abs(h1*h2) / 8
}

// quantize turns taps into 24-bit signed values, scaled by gain, clamped.
func quantize(h []float64, gain float64) []int32 {
	out := make([]int32, len(h))
	for i, v := range h {
		q := math.Round(v * gain * full24)
		q = math.Max(-full24-1, math.Min(full24, q))
		out[i] = int32(q)
	}
	return out
}

// bytes24 packs values three bytes each, least significant byte first.
func bytes24(v []int32) []byte {
	out := make([]byte, 0, 3*len(v))
	for _, x := range v {
		u := uint32(x) & 0xFFFFFF
		out = append(out, byte(u), byte(u>>8), byte(u>>16))
	}
	return out
}
