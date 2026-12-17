// SPDX-License-Identifier: GPL-2.0-only

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// control is one entry of "amixer contents".
type control struct {
	name, kind, value string
	items             []string // enumerated controls
	min, max          int      // integer controls
}

var (
	namePattern  = regexp.MustCompile(`name='([^']*)'`)
	typePattern  = regexp.MustCompile(`type=([A-Z]+)`)
	rangePattern = regexp.MustCompile(`min=(-?\d+),max=(-?\d+)`)
	itemPattern  = regexp.MustCompile(`; Item #\d+ '(.*)'`)
)

func parseContents(out string) map[string]control {
	all := map[string]control{}
	var c control
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "numid=") {
			c = control{}
			if m := namePattern.FindStringSubmatch(line); m != nil {
				c.name = m[1]
			}
		} else if m := itemPattern.FindStringSubmatch(line); m != nil {
			c.items = append(c.items, m[1])
		} else if m := typePattern.FindStringSubmatch(line); m != nil {
			c.kind = m[1]
			if r := rangePattern.FindStringSubmatch(line); r != nil {
				c.min, _ = strconv.Atoi(r[1])
				c.max, _ = strconv.Atoi(r[2])
			}
		} else if v, ok := strings.CutPrefix(line, ": values="); ok {
			c.value = v
			all[c.name] = c
		}
	}
	return all
}

// tunable lists the controls the web page offers as settings, in page order.
// Volume and the custom filter have their own sections, with their own checks.
var tunable = []struct{ group, name, help string }{
	{"Filters", "DSP Filter Shape", "The chip's own oversampling filter"},
	{"Filters", "IIR Filter Switch", "Output low-pass filter"},
	{"Filters", "IIR Filter Bandwidth", "Cut-off of the output low-pass filter"},
	{"Filters", "Oversampling Filter Switch", "Off only for input already upsampled 8x; other playback is then refused"},
	{"Filters", "Custom Filter Even Stage 2 Switch", "28 taps (on) or 27 (off); loading a filter sets this"},
	{"Sound", "Digital Playback Switch", "Left, right: off mutes"},
	{"Sound", "Channel Mode", ""},
	{"Sound", "Phase Invert Switch", "Left, right"},
	{"Sound", "Deemphasis", "Only for old pre-emphasised recordings"},
	{"Sound", "Volume Ramp Time", "Higher fades more slowly"},
	{"Clock and muting", "DPLL Bandwidth", "Lower rejects more jitter; raise only if you hear dropouts"},
	{"Clock and muting", "Lock Loss Mute Switch", "Mute if the incoming clock is lost"},
	{"Clock and muting", "Lock Loss Output Low Switch", "Force outputs low if the clock is lost"},
	{"Clock and muting", "Soft Start Time", "Length of the start and stop ramp"},
	{"Clock and muting", "Automute Time", "0 is off"},
	{"Clock and muting", "Automute Threshold", "That many dB below full scale"},
	{"Clock and muting", "Automute Ramp Down Switch", ""},
	{"Distortion trim", "THD Compensation Switch", "Tuning needs measuring equipment"},
	{"Distortion trim", "THD 2nd Harmonic Coefficient", ""},
	{"Distortion trim", "THD 3rd Harmonic Coefficient", ""},
	{"Board pins", "GPIO1 Function", "May drive an LED"},
	{"Board pins", "GPIO2 Function", "May drive an LED"},
}

type option struct{ Value, Label string }

type field struct {
	Name, Help, Value string
	Options           []option // empty for a number
	Min, Max          int
}

type group struct {
	Title  string
	Fields []field
}

// options lists the values a control accepts, or nil for an integer.
func (c control) options() []option {
	switch c.kind {
	case "ENUMERATED":
		o := make([]option, len(c.items))
		for i, label := range c.items {
			o[i] = option{strconv.Itoa(i), label}
		}
		return o
	case "BOOLEAN":
		values := []string{"off", "on"}
		if strings.Contains(c.value, ",") {
			values = []string{"off,off", "on,off", "off,on", "on,on"}
		}
		o := make([]option, len(values))
		for i, v := range values {
			o[i] = option{v, strings.ReplaceAll(v, ",", ", ")}
		}
		return o
	}
	return nil
}

func groups(all map[string]control) []group {
	var gs []group
	for _, t := range tunable {
		c, ok := all[t.name]
		if !ok {
			continue
		}
		if len(gs) == 0 || gs[len(gs)-1].Title != t.group {
			gs = append(gs, group{Title: t.group})
		}
		g := &gs[len(gs)-1]
		g.Fields = append(g.Fields, field{t.name, t.help, c.value, c.options(), c.min, c.max})
	}
	return gs
}

// check refuses a setting that is not on the page or a value out of range.
func check(all map[string]control, name, value string) error {
	c, ok := all[name]
	listed := false
	for _, t := range tunable {
		listed = listed || t.name == name
	}
	if !ok || !listed {
		return fmt.Errorf("%q cannot be changed here", name)
	}
	if o := c.options(); o != nil {
		if slices.ContainsFunc(o, func(o option) bool { return o.Value == value }) {
			return nil
		}
	} else if n, err := strconv.Atoi(value); err == nil && n >= c.min && n <= c.max {
		return nil
	}
	return fmt.Errorf("bad value %q for %s", value, name)
}

var coefficients = regexp.MustCompile(`Stage ([12]) Coefficients' ([0-9a-fx,]+)`)

// loadedFilter names the filter whose coefficients the driver holds.  Some
// filters are the same for both rate families, so there may be two names.
func loadedFilter(dir string, all map[string]control) string {
	stage1 := all["Custom Filter Stage 1 Coefficients"].value
	stage2 := all["Custom Filter Stage 2 Coefficients"].value
	if strings.Trim(stage1, "0x,") == "" {
		return "none"
	}
	paths, _ := filepath.Glob(filepath.Join(dir, "*.sh"))
	var names []string
	for _, p := range paths {
		script, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		var s [3]string
		for _, m := range coefficients.FindAllStringSubmatch(string(script), -1) {
			s[m[1][0]-'0'] = m[2]
		}
		if unpad(s[1]) == unpad(stage1) && unpad(s[2]) == unpad(stage2) {
			names = append(names, strings.TrimSuffix(filepath.Base(p), ".sh"))
		}
	}
	if len(names) > 0 {
		return strings.Join(names, " or ")
	}
	return "unknown (not one of the installed filters)"
}

// unpad drops trailing zero bytes: the scripts write fewer stage 2 bytes than
// the control holds.
func unpad(list string) string {
	for strings.HasSuffix(list, ",0x00") {
		list = strings.TrimSuffix(list, ",0x00")
	}
	return list
}

// readOnlyRoot reports a root file system held in RAM over a read-only card,
// where nothing changed here outlives a reboot.
func readOnlyRoot() bool {
	mounts, err := os.ReadFile("/proc/mounts")
	if err != nil {
		return false
	}
	for _, line := range strings.Split(string(mounts), "\n") {
		if f := strings.Fields(line); len(f) > 2 && f[1] == "/" && f[2] == "overlay" {
			return true
		}
	}
	return false
}

// stream describes what is playing, from ALSA's hw_params file.
func stream(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return "unknown"
	}
	params := map[string]string{}
	for _, line := range strings.Split(string(data), "\n") {
		if key, value, ok := strings.Cut(line, ": "); ok {
			params[key], _, _ = strings.Cut(value, " ")
		}
	}
	if params["rate"] == "" {
		return "nothing"
	}
	return params["format"] + " at " + params["rate"] + " Hz"
}
