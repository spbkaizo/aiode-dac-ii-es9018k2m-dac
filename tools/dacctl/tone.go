// SPDX-License-Identifier: GPL-2.0-only

package main

import (
	"bufio"
	"encoding/binary"
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"strconv"
)

type toneSpec struct {
	freq, db      float64
	rate, seconds int
}

func parseTone(args []string) (toneSpec, error) {
	var t toneSpec
	fs := flag.NewFlagSet("tone", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.Float64Var(&t.freq, "freq", 1000, "frequency in Hz")
	fs.Float64Var(&t.db, "db", -20, "level in dBFS")
	fs.IntVar(&t.rate, "rate", 44100, "sample rate in Hz")
	fs.IntVar(&t.seconds, "seconds", 10, "duration")
	if err := fs.Parse(args); err != nil || fs.NArg() != 0 {
		return t, errUsage
	}
	switch {
	case t.rate < 8000 || t.rate > 384000:
		return t, fmt.Errorf("rate must be between 8000 and 384000")
	case !(t.freq > 0 && t.freq < float64(t.rate)/2):
		return t, fmt.Errorf("frequency must be below half the sample rate")
	case !(t.db <= 0 && t.db >= -150):
		return t, fmt.Errorf("level must be between -150 and 0 dBFS")
	case t.seconds < 1 || t.seconds > 3600:
		return t, fmt.Errorf("duration must be between 1 and 3600 seconds")
	}
	return t, nil
}

// write produces stereo S32_LE samples, with a 10 ms fade at both ends.
func (t toneSpec) write(w io.Writer) error {
	out := bufio.NewWriter(w)
	n, ramp := t.rate*t.seconds, t.rate/100
	peak := math.Pow(10, t.db/20) * math.MaxInt32
	var frame [8]byte
	for i := 0; i < n; i++ {
		fade := math.Min(1, math.Min(float64(i), float64(n-1-i))/float64(ramp))
		v := uint32(int32(math.Round(peak * fade * math.Sin(2*math.Pi*t.freq*float64(i)/float64(t.rate)))))
		binary.LittleEndian.PutUint32(frame[:4], v)
		binary.LittleEndian.PutUint32(frame[4:], v)
		if _, err := out.Write(frame[:]); err != nil {
			return err
		}
	}
	return out.Flush()
}

func (a app) tone(args []string) error {
	t, err := parseTone(args)
	if err != nil {
		return err
	}
	// hw: so that no resampling or software volume changes the level
	cmd := exec.Command("aplay", "-q", "-D", "hw:"+a.mixer.cardName(), "-t", "raw",
		"-f", "S32_LE", "-c", "2", "-r", strconv.Itoa(t.rate))
	cmd.Stderr = os.Stderr
	pipe, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	writeErr := t.write(pipe)
	pipe.Close()
	if err := cmd.Wait(); err != nil {
		return fmt.Errorf("aplay (is something else using the DAC?): %w", err)
	}
	return writeErr
}
