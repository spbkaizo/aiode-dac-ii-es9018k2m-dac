// SPDX-License-Identifier: GPL-2.0-only

package main

import (
	"encoding/binary"
	"fmt"
	"io"
	"math/bits"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// From linux/input-event-codes.h
const (
	evKey         = 1
	keyMute       = 113
	keyVolumeDown = 114
	keyVolumeUp   = 115

	keyPressed = 1
	keyRepeat  = 2
)

// An input_event is a struct timeval (two longs), u16 type, u16 code, s32 value.
const (
	timevalSize = 2 * bits.UintSize / 8
	eventSize   = timevalSize + 8
)

// irAction gives the amixer arguments for a key event, or nil to ignore it.
func irAction(kind, code uint16, value int32, step float64) []string {
	if kind != evKey || (value != keyPressed && value != keyRepeat) {
		return nil
	}
	db := strconv.FormatFloat(step, 'f', 1, 64) + "dB"
	switch {
	case code == keyVolumeUp:
		return []string{"-q", "sset", "Digital", db + "+"}
	case code == keyVolumeDown:
		return []string{"-q", "sset", "Digital", db + "-"}
	case code == keyMute && value == keyPressed:
		return []string{"-q", "sset", "Digital", "toggle"}
	}
	return nil
}

func (a app) handleEvents(r io.Reader, step float64) error {
	buf := make([]byte, eventSize)
	for {
		if _, err := io.ReadFull(r, buf); err != nil {
			return err
		}
		e := buf[timevalSize:]
		args := irAction(binary.NativeEndian.Uint16(e), binary.NativeEndian.Uint16(e[2:]),
			int32(binary.NativeEndian.Uint32(e[4:])), step)
		if args == nil {
			continue
		}
		// A failed change, such as a card being reloaded, must not stop the daemon
		if _, err := a.mixer.simple(args...); err != nil {
			fmt.Fprintln(os.Stderr, "dacctl:", err)
		}
	}
}

// findReceiver returns the input device of the GPIO IR receiver under sysfs.
func findReceiver(sys string) (string, error) {
	receivers, err := filepath.Glob(filepath.Join(sys, "class/rc/rc*"))
	if err != nil {
		return "", err
	}
	for _, rc := range receivers {
		uevent, err := os.ReadFile(filepath.Join(rc, "uevent"))
		if err != nil || !strings.Contains(string(uevent), "DRV_NAME=gpio_ir_recv") {
			continue
		}
		events, _ := filepath.Glob(filepath.Join(rc, "input*/event*"))
		if len(events) > 0 {
			return "/dev/input/" + filepath.Base(events[0]), nil
		}
	}
	return "", fmt.Errorf("no GPIO IR receiver; add dtoverlay=gpio-ir,gpio_pin=26 to config.txt and reboot")
}

func (a app) ir() error {
	conf, err := readConfig(a.config)
	if err != nil {
		return err
	}
	step := 1.0
	if s := conf["ir_step_db"]; s != "" {
		step, err = strconv.ParseFloat(s, 64)
		if err != nil || !(step >= 0.5 && step <= 10) {
			return fmt.Errorf("ir_step_db must be between 0.5 and 10")
		}
	}
	device := conf["ir_device"]
	if device == "" {
		if device, err = findReceiver("/sys"); err != nil {
			return err
		}
	}
	f, err := os.Open(device)
	if err != nil {
		return err
	}
	defer f.Close()
	fmt.Fprintln(a.out, "listening on", device)
	return a.handleEvents(f, step)
}
