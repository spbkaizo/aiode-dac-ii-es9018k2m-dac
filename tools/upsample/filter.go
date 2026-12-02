// SPDX-License-Identifier: GPL-2.0-only

package main

import (
	"math"
)

// taps per phase; the prototype filter has L*phaseTaps coefficients.
const phaseTaps = 128

// stopbandDB is the Kaiser design attenuation.
const stopbandDB = 130.0

func bessel0(x float64) float64 {
	sum, term := 1.0, 1.0
	for k := 1; k < 60; k++ {
		term *= (x / (2 * float64(k))) * (x / (2 * float64(k)))
		sum += term
		if term < 1e-18*sum {
			break
		}
	}
	return sum
}

func kaiserBeta(a float64) float64 {
	switch {
	case a > 50:
		return 0.1102 * (a - 8.7)
	case a >= 21:
		return 0.5842*math.Pow(a-21, 0.4) + 0.07886*(a-21)
	}
	return 0
}

// designFilter returns the polyphase interpolation filter for factor l as
// phases[p][k], where output sample n*l+p is sum over k of phases[p][k]*x[n-k].
// It is a Kaiser-windowed sinc with its cutoff at the input Nyquist frequency
// and unity gain at DC.
func designFilter(l int) [][]float64 {
	n := l * phaseTaps
	h := make([]float64, n)
	beta := kaiserBeta(stopbandDB)
	centre := float64(n-1) / 2
	i0b := bessel0(beta)
	var sum float64
	for i := range h {
		t := (float64(i) - centre) / float64(l)
		var sinc float64
		if t == 0 {
			sinc = 1
		} else {
			sinc = math.Sin(math.Pi*t) / (math.Pi * t)
		}
		r := (float64(i) - centre) / centre
		w := bessel0(beta*math.Sqrt(math.Max(0, 1-r*r))) / i0b
		h[i] = sinc * w
		sum += h[i]
	}
	// The coefficients sum to l, so each phase has unity DC gain.
	for i := range h {
		h[i] *= float64(l) / sum
	}
	phases := make([][]float64, l)
	for p := range phases {
		phases[p] = make([]float64, phaseTaps)
		for k := 0; k < phaseTaps; k++ {
			phases[p][k] = h[k*l+p]
		}
	}
	return phases
}

// response is the magnitude of the prototype filter at frequency f (Hz) for
// input rate fs and factor l, normalised to its DC gain, for tests.
func response(phases [][]float64, fs float64, f float64) float64 {
	l := len(phases)
	w := 2 * math.Pi * f / (fs * float64(l))
	var re, im float64
	for p := range phases {
		for k, c := range phases[p] {
			i := float64(k*l + p)
			re += c * math.Cos(w*i)
			im -= c * math.Sin(w*i)
		}
	}
	return math.Hypot(re, im) / float64(l)
}

// upsampler holds the state for one channel.
type upsampler struct {
	phases [][]float64
	hist   []float64 // newest first
}

func newUpsampler(phases [][]float64) *upsampler {
	return &upsampler{phases: phases, hist: make([]float64, phaseTaps)}
}

// push feeds one input sample and writes len(phases) output samples into out.
func (u *upsampler) push(x float64, out []float64) {
	copy(u.hist[1:], u.hist[:len(u.hist)-1])
	u.hist[0] = x
	for p, ph := range u.phases {
		var acc float64
		for k, c := range ph {
			acc += c * u.hist[k]
		}
		out[p] = acc
	}
}
