// SPDX-License-Identifier: GPL-2.0-only

package main

import (
	"fmt"
	"strings"
)

type setting struct{ control, value string }

// Both presets set the same controls, so either one undoes the other.  Volume,
// DPLL bandwidth, GPIO and routing are left alone.
//
// "vendor" is what the board maker's closed driver wrote, as measured by
// https://github.com/kaycho-yuc/aoide-dacii-linux-driver (docs/register-map.md).
// Its master trim of -0.78 dB has no control here and is not applied.  "default"
// is the chip's power-on state.  The THD coefficients come before the switch.
var presets = map[string][]setting{
	"vendor": {
		{"Custom Filter Switch", "off"},
		{"DSP Filter Shape", "2"}, // minimum phase
		{"THD 2nd Harmonic Coefficient", "272"},
		{"THD 3rd Harmonic Coefficient", "0"},
		{"THD Compensation Switch", "on"},
		{"Automute Time", "6"},
		{"Automute Threshold", "16"}, // -111 dB
		{"Automute Ramp Down Switch", "on"},
	},
	"default": {
		{"Custom Filter Switch", "off"},
		{"DSP Filter Shape", "0"}, // fast roll-off
		{"THD Compensation Switch", "off"},
		{"THD 2nd Harmonic Coefficient", "0"},
		{"THD 3rd Harmonic Coefficient", "0"},
		{"Automute Time", "0"},
		{"Automute Threshold", "23"}, // -104 dB
		{"Automute Ramp Down Switch", "off"},
	},
}

func (a app) preset(args []string) error {
	if len(args) != 1 {
		return errUsage
	}
	settings, ok := presets[args[0]]
	if !ok {
		return errUsage
	}
	var done []string
	for _, s := range settings {
		if err := a.mixer.set(s.control, s.value); err != nil {
			if len(done) > 0 {
				err = fmt.Errorf("%w (already changed: %s)", err, strings.Join(done, ", "))
			}
			return err
		}
		done = append(done, s.control)
	}
	fmt.Fprintln(a.out, "applied the", args[0], "preset")
	return nil
}
