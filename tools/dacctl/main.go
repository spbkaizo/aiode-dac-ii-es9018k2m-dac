// SPDX-License-Identifier: GPL-2.0-only

// Command dacctl controls the Aoide DAC II (ES9018K2M) through amixer.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
)

const usage = `usage: dacctl [-card name] <command>

  status                     lock, sample rate, volume and filter state
  volume [dB]                show or set the volume (0 or negative dB)
  filter list                filters that can be loaded
  filter load <name>|off     load a custom filter, or go back to the built-in one
  filter restore             apply the settings, volume and filter in the config file (used at boot)
  filter ab <name>           load a filter and switch between it and the built-in one
  preset vendor|default      sound settings of the board maker's driver, or the chip's own
  tone [-freq Hz] [-db dBFS] [-rate Hz] [-seconds n]
                             play a sine wave, for measurements
  web                        control page for a browser, for phones too
  ir                         act on volume and mute keys from the IR receiver
`

var errUsage = errors.New("bad usage")

type app struct {
	mixer     mixer
	filterDir string
	config    string
	in        io.Reader
	out       io.Writer
}

func main() {
	card := flag.String("card", envOr("CARD", "es9018k2mdac"), "ALSA card name")
	dir := flag.String("filters", "/usr/share/es9018k2m/filters", "directory of filter scripts")
	config := flag.String("config", "/etc/es9018k2m/dacctl.conf", "configuration file")
	flag.Usage = func() { fmt.Fprint(os.Stderr, usage) }
	flag.Parse()

	a := app{mixer: amixer{name: *card}, filterDir: *dir, config: *config, in: os.Stdin, out: os.Stdout}
	if err := a.run(flag.Args()); err != nil {
		if errors.Is(err, errUsage) {
			fmt.Fprint(os.Stderr, usage)
			os.Exit(2)
		}
		fmt.Fprintln(os.Stderr, "dacctl:", err)
		os.Exit(1)
	}
}

func envOr(name, fallback string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return fallback
}

func (a app) run(args []string) error {
	if len(args) == 0 {
		return errUsage
	}
	switch cmd, rest := args[0], args[1:]; cmd {
	case "status":
		return a.status()
	case "volume":
		return a.volume(rest)
	case "filter":
		return a.filter(rest)
	case "preset":
		return a.preset(rest)
	case "tone":
		return a.tone(rest)
	case "web":
		if len(rest) != 0 {
			return errUsage
		}
		return a.serveWeb()
	case "ir":
		return a.ir()
	}
	return errUsage
}
