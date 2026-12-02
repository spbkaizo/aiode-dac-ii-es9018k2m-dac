// SPDX-License-Identifier: GPL-2.0-only

// Command upsample raises the sample rate of raw stereo PCM by a factor of 8,
// 4 or 2 so that it reaches 352.8 or 384 kHz, for the ES9018K2M with its own
// oversampling filter bypassed ("Oversampling Filter Switch" off).
//
//	... | upsample -rate 44100 -format S16_LE | aplay -D hw:es9018k2mdac \
//	      -t raw -f S32_LE -r 352800 -c 2
package main

import (
	"bufio"
	"encoding/binary"
	"flag"
	"fmt"
	"io"
	"math"
	"os"
)

// targetRate picks the 8x rate for the input's rate family and the factor.
func targetRate(in int) (out, factor int, err error) {
	for _, base := range []int{44100, 48000} {
		for _, f := range []int{8, 4, 2, 1} {
			if in*f == base*8 {
				return in * f, f, nil
			}
		}
	}
	return 0, 0, fmt.Errorf("rate %d: need 44.1/48/88.2/96/176.4/192 kHz", in)
}

func main() {
	rate := flag.Int("rate", 44100, "input sample rate")
	format := flag.String("format", "S16_LE", "input format: S16_LE or S32_LE (output is always S32_LE)")
	gain := flag.Float64("gain", -1, "gain in dB, to leave headroom for inter-sample peaks")
	flag.Parse()

	out, factor, err := targetRate(*rate)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	var width int
	var scale float64
	switch *format {
	case "S16_LE":
		width, scale = 2, 1<<15
	case "S32_LE":
		width, scale = 4, 1<<31
	default:
		fmt.Fprintln(os.Stderr, "format must be S16_LE or S32_LE")
		os.Exit(2)
	}
	fmt.Fprintf(os.Stderr, "upsample: %d Hz x%d -> %d Hz, gain %.1f dB\n", *rate, factor, out, *gain)

	g := math.Pow(10, *gain/20)
	var ups [2]*upsampler
	if factor > 1 {
		ph := designFilter(factor)
		ups[0], ups[1] = newUpsampler(ph), newUpsampler(ph)
	}
	in := bufio.NewReaderSize(os.Stdin, 1<<16)
	w := bufio.NewWriterSize(os.Stdout, 1<<16)
	defer w.Flush()

	frame := make([]byte, 2*width)
	var buf [2][8]float64
	var ob [8]byte
	for {
		if _, err := io.ReadFull(in, frame); err != nil {
			break
		}
		for c := 0; c < 2; c++ {
			var s float64
			if width == 2 {
				s = float64(int16(binary.LittleEndian.Uint16(frame[c*2:])))
			} else {
				s = float64(int32(binary.LittleEndian.Uint32(frame[c*4:])))
			}
			x := s / scale * g
			if factor == 1 {
				buf[c][0] = x
			} else {
				ups[c].push(x, buf[c][:factor])
			}
		}
		for p := 0; p < factor; p++ {
			for c := 0; c < 2; c++ {
				v := math.Round(buf[c][p] * (1 << 31))
				if v > math.MaxInt32 {
					v = math.MaxInt32
				} else if v < math.MinInt32 {
					v = math.MinInt32
				}
				binary.LittleEndian.PutUint32(ob[c*4:], uint32(int32(v)))
			}
			w.Write(ob[:8])
		}
	}
}
