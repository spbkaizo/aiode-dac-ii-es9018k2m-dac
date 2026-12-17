// SPDX-License-Identifier: GPL-2.0-only

package main

import (
	"bufio"
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

func (a app) status() error {
	for _, c := range []struct{ label, control string }{
		{"Locked", "DAC Locked"},
		{"Measured rate", "DAC Measured Sample Rate"},
		{"Automuted", "DAC Automuted"},
		{"Built-in shape", "DSP Filter Shape"},
		{"Custom filter", "Custom Filter Switch"},
		{"THD comp.", "THD Compensation Switch"},
		{"Automute time", "Automute Time"},
		{"Oversampling", "Oversampling Filter Switch"},
	} {
		v, err := a.mixer.get(c.control)
		if err != nil {
			return err
		}
		if c.control == "DSP Filter Shape" {
			v = shapeName(v)
		}
		fmt.Fprintf(a.out, "%-15s %s\n", c.label, v)
	}
	db, err := a.currentVolume()
	if err != nil {
		return err
	}
	fmt.Fprintf(a.out, "%-15s %s\n", "Volume", db)
	return nil
}

func shapeName(v string) string {
	names := []string{"Fast Roll-Off", "Slow Roll-Off", "Minimum Phase"}
	if i, err := strconv.Atoi(v); err == nil && i >= 0 && i < len(names) {
		return names[i]
	}
	return v
}

var dbPattern = regexp.MustCompile(`\[(-?[0-9]+\.[0-9]+)dB\]`)

func (a app) currentVolume() (string, error) {
	out, err := a.mixer.simple("sget", "Digital")
	if err != nil {
		return "", err
	}
	m := dbPattern.FindAllStringSubmatch(out, -1)
	if len(m) == 0 {
		return "", fmt.Errorf("no volume in amixer output")
	}
	left, right := m[0][1], m[len(m)-1][1]
	if left == right {
		return left + " dB", nil
	}
	return left + " dB left, " + right + " dB right", nil
}

func (a app) volume(args []string) error {
	switch len(args) {
	case 0:
	case 1:
		db, err := strconv.ParseFloat(strings.TrimSuffix(args[0], "dB"), 64)
		if err != nil || math.IsNaN(db) || db > 0 || db < -127.5 {
			return fmt.Errorf("volume must be between -127.5 and 0 dB")
		}
		// "--" stops amixer reading a negative value as an option
		if _, err := a.mixer.simple("-q", "--", "sset", "Digital", fmt.Sprintf("%.1fdB", db)); err != nil {
			return err
		}
	default:
		return errUsage
	}
	v, err := a.currentVolume()
	if err != nil {
		return err
	}
	fmt.Fprintln(a.out, v)
	return nil
}

var filterName = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

func (a app) filters() ([]string, error) {
	paths, err := filepath.Glob(filepath.Join(a.filterDir, "*.sh"))
	if err != nil {
		return nil, err
	}
	if len(paths) == 0 {
		return nil, fmt.Errorf("no filters in %s", a.filterDir)
	}
	names := make([]string, len(paths))
	for i, p := range paths {
		names[i] = strings.TrimSuffix(filepath.Base(p), ".sh")
	}
	sort.Strings(names)
	return names, nil
}

func (a app) load(name string) error {
	if name == "off" {
		return a.mixer.set("Custom Filter Switch", "off")
	}
	if !filterName.MatchString(name) {
		return fmt.Errorf("bad filter name %q", name)
	}
	path := filepath.Join(a.filterDir, name+".sh")
	if _, err := os.Stat(path); err != nil {
		return fmt.Errorf("no filter %q (see: dacctl filter list)", name)
	}
	cmd := exec.Command("/bin/sh", path)
	cmd.Env = append(os.Environ(), "CARD="+a.mixer.cardName())
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("loading %s: %v: %s", name, err, strings.TrimSpace(string(out)))
	}
	return nil
}

// restore applies the settings and the filter named in the configuration file,
// waiting for the card to appear at boot.  Settings are lines such as
// "set DPLL Bandwidth = 3" and "volume = -30"; the filter is "filter = sharp-44".
func (a app) restore(wait time.Duration) error {
	conf, err := readConfig(a.config)
	if err != nil {
		return err
	}
	var settings []string
	for key := range conf {
		if _, ok := strings.CutPrefix(key, "set "); ok {
			settings = append(settings, key)
		}
	}
	sort.Strings(settings)
	name, volume := conf["filter"], conf["volume"]
	if name == "off" {
		name = ""
	}
	if name == "" && volume == "" && len(settings) == 0 {
		fmt.Fprintln(a.out, "no filter configured; leaving the built-in filter")
		return nil
	}
	deadline := time.Now().Add(wait)
	for {
		if _, err = a.mixer.get("Custom Filter Switch"); err == nil {
			break
		}
		if time.Now().After(deadline) {
			return err
		}
		time.Sleep(time.Second)
	}

	// Carry on past a bad line, so one typo does not undo the rest
	var errs []error
	if len(settings) > 0 {
		out, err := a.mixer.contents()
		if err != nil {
			return err
		}
		known := parseContents(out)
		for _, key := range settings {
			control := strings.TrimPrefix(key, "set ")
			if err := check(known, control, conf[key]); err != nil {
				errs = append(errs, err)
			} else if err := a.mixer.set(control, conf[key]); err != nil {
				errs = append(errs, err)
			} else {
				fmt.Fprintf(a.out, "set %s = %s\n", control, conf[key])
			}
		}
	}
	if volume != "" {
		if err := a.volume([]string{volume}); err != nil {
			errs = append(errs, err)
		}
	}
	if name == "" {
		fmt.Fprintln(a.out, "no filter configured; leaving the built-in filter")
	} else if err := a.load(name); err != nil {
		errs = append(errs, err)
	} else {
		fmt.Fprintln(a.out, "loaded", name)
	}
	return errors.Join(errs...)
}

func (a app) filter(args []string) error {
	switch {
	case len(args) == 1 && args[0] == "list":
		names, err := a.filters()
		if err != nil {
			return err
		}
		fmt.Fprintln(a.out, strings.Join(names, "\n"))
		return nil
	case len(args) == 2 && args[0] == "load":
		return a.load(args[1])
	case len(args) == 1 && args[0] == "restore":
		return a.restore(30 * time.Second)
	case len(args) == 2 && args[0] == "ab" && args[1] != "off":
		return a.ab(args[1])
	}
	return errUsage
}

// ab switches between a custom filter and the built-in one on each Enter, and
// leaves the custom filter switch as it found it.
func (a app) ab(name string) (err error) {
	before, err := a.mixer.get("Custom Filter Switch")
	if err != nil {
		return err
	}
	if err := a.load(name); err != nil {
		return err
	}
	defer func() {
		if e := a.mixer.set("Custom Filter Switch", before); err == nil {
			err = e
		}
	}()
	on := true
	lines := bufio.NewScanner(a.in)
	for {
		now := "built-in"
		if on {
			now = name
		}
		fmt.Fprintf(a.out, "playing through %s. Enter switches, q quits: ", now)
		if !lines.Scan() || strings.TrimSpace(lines.Text()) == "q" {
			fmt.Fprintln(a.out)
			return lines.Err()
		}
		on = !on
		value := "off"
		if on {
			value = "on"
		}
		if err := a.mixer.set("Custom Filter Switch", value); err != nil {
			return err
		}
	}
}

// readConfig reads "key = value" lines; # starts a comment.  A missing file is
// an empty configuration.
func readConfig(path string) (map[string]string, error) {
	conf := map[string]string{}
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return conf, nil
	}
	if err != nil {
		return nil, err
	}
	for n, line := range strings.Split(string(data), "\n") {
		line, _, _ = strings.Cut(line, "#")
		if line = strings.TrimSpace(line); line == "" {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			return nil, fmt.Errorf("%s:%d: expected key = value", path, n+1)
		}
		conf[strings.TrimSpace(key)] = strings.TrimSpace(value)
	}
	return conf, nil
}
