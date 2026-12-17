// SPDX-License-Identifier: GPL-2.0-only

package main

import (
	"bytes"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
)

// mixer is the part of ALSA that dacctl needs.
type mixer interface {
	cardName() string
	// get returns a control's current value as amixer prints it.
	get(control string) (string, error)
	set(control, value string) error
	// contents returns every control, as "amixer contents" prints them.
	contents() (string, error)
	// simple runs "amixer sget" or "sset" on a simple control.
	simple(args ...string) (string, error)
}

type amixer struct{ name string }

func (m amixer) cardName() string { return m.name }

func (m amixer) run(args ...string) (string, error) {
	cmd := exec.Command("amixer", append([]string{"-c", m.name}, args...)...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return "", fmt.Errorf("amixer (card %s; are you in the audio group?): %s", m.name, msg)
	}
	return stdout.String(), nil
}

func (m amixer) get(control string) (string, error) {
	out, err := m.run("cget", "name="+quote(control))
	if err != nil {
		return "", err
	}
	return parseValue(out)
}

func (m amixer) set(control, value string) error {
	// "--" stops amixer reading a negative value as an option
	_, err := m.run("-q", "--", "cset", "name="+quote(control), value)
	return err
}

func (m amixer) contents() (string, error) { return m.run("contents") }

func (m amixer) simple(args ...string) (string, error) { return m.run(args...) }

// quote protects the spaces in a control name from amixer's own parser.
func quote(s string) string { return strconv.Quote(s) }

// parseValue finds the "  : values=..." line in the output of amixer cget.
func parseValue(out string) (string, error) {
	for _, line := range strings.Split(out, "\n") {
		if v, ok := strings.CutPrefix(strings.TrimSpace(line), ": values="); ok {
			return v, nil
		}
	}
	return "", fmt.Errorf("no value in amixer output")
}
