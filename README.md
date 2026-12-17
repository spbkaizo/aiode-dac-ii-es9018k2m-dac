
# es9018k2m kernel module

[![CI](https://github.com/spbkaizo/aiode-dac-ii-es9018k2m-dac/actions/workflows/ci.yml/badge.svg)](https://github.com/spbkaizo/aiode-dac-ii-es9018k2m-dac/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/spbkaizo/aiode-dac-ii-es9018k2m-dac?include_prereleases&sort=semver)](https://github.com/spbkaizo/aiode-dac-ii-es9018k2m-dac/releases)
[![License: GPL v2](https://img.shields.io/badge/license-GPL--2.0-blue.svg)](LICENSE)
[![Go](https://img.shields.io/github/go-mod/go-version/spbkaizo/aiode-dac-ii-es9018k2m-dac?filename=tools%2Ffirgen%2Fgo.mod&label=tools)](tools/)
![Kernel](https://img.shields.io/badge/kernel-6.1%20to%206.18-informational)
![Raspberry Pi](https://img.shields.io/badge/Raspberry%20Pi-4B-c51a4a)
![DKMS](https://img.shields.io/badge/DKMS-supported-success)
![Chip](https://img.shields.io/badge/DAC-ES9018K2M-lightgrey)

Based on information freely available from the internet and prior code.

Targets Raspberry Pi kernels 6.1 and later. `es9018k2m.c` drives the DAC chip;
the sound card itself is the kernel's `simple-audio-card`, described in the overlay.

## Install

New here? See the [getting started guide](docs/getting-started.md) (Raspberry Pi OS, Volumio, AirPlay, troubleshooting).

**From the APT repository** (signed):

    sudo curl -fsSL https://spbkaizo.github.io/aiode-dac-ii-es9018k2m-dac/key.asc \
        -o /etc/apt/keyrings/es9018k2m.asc
    echo "deb [signed-by=/etc/apt/keyrings/es9018k2m.asc] https://spbkaizo.github.io/aiode-dac-ii-es9018k2m-dac stable main" | \
        sudo tee /etc/apt/sources.list.d/es9018k2m.list
    sudo apt update && sudo apt install es9018k2m-dkms

**From a release:** download `es9018k2m-dkms_<version>_all.deb` from the
[releases page](https://github.com/spbkaizo/aiode-dac-ii-es9018k2m-dac/releases) and
`sudo apt install ./es9018k2m-dkms_*.deb`.

The repository key's fingerprint is `C78A 84F6 BE60 5FCF D7EF  DEEA 0B05 0BDB EF9A 3B97`.

Either way, then add `dtparam=i2c_arm=on` and `dtoverlay=es9018k2m-dac` to
`/boot/firmware/config.txt` and reboot. The package installs the DKMS source (rebuilt after
each kernel update), the compiled overlay, and an example `asound.conf` under
`/usr/share/doc/es9018k2m-dkms/examples/`.

**From source.** DKMS rebuilds the modules after each kernel update. Run as root from this directory:

1. `apt install dkms device-tree-compiler linux-headers-rpi-v8`
2. `dkms install .`
3. `make dtbs install_dtb`
4. Add `dtparam=i2c_arm=on` and `dtoverlay=es9018k2m-dac` to `/boot/firmware/config.txt`
5. Reboot

## Control tools

The `es9018k2m-tools` package (`sudo apt install es9018k2m-tools`) adds `dacctl`:

    dacctl status                 # lock, sample rate, volume, filter
    dacctl volume -18             # in dB
    dacctl filter list
    dacctl filter load sharp-44   # or "off"
    dacctl filter ab nos-44       # switch against the built-in filter with Enter
    dacctl preset vendor          # or "default"; see below
    dacctl tone -freq 1000 -db -20 -seconds 30
    dacctl web                    # control page, see below

Run it as root or as a member of the `audio` group.

**Vendor preset:** `dacctl preset vendor` applies the sound settings of the board maker's
closed driver, as
[measured by kaycho-yuc](https://github.com/kaycho-yuc/aoide-dacii-linux-driver/blob/main/docs/register-map.md):
minimum phase filter, THD compensation (2nd harmonic 272) and automute at -111 dB.
`dacctl preset default` returns those controls to the chip's own values. Neither changes the
volume. The vendor's -0.78 dB master trim is not applied. Nothing here shows that the vendor
settings measure or sound better. `sudo alsactl store` keeps them across reboots.

**Keep a filter across reboots:** set `filter = sharp-44` in
`/etc/es9018k2m/dacctl.conf`. `es9018k2m-filter.service` loads it at boot, after the saved
mixer state. The same file can set `volume = -30` and any setting from the web page with
lines such as `set DPLL Bandwidth = 3`. No filter is
set by default.

**Web page:** what is playing, which filter is loaded, volume, presets and every chip setting
except the raw coefficients, from a browser. It is off until you run
`sudo systemctl enable --now es9018k2m-web`, and then listens on `127.0.0.1:8032`. To use it
from a phone, set `web_listen = 0.0.0.0:8032` in `/etc/es9018k2m/dacctl.conf`, restart the
service and open `http://<hostname>.local:8032`. To use another DNS name, add it to `web_hosts`. **It has no login:** anyone on that network
can change the settings, so use it only on a network you trust. The page will not set the
volume above -6 dB (`web_max_db`); other programs are not limited by this.

**Infrared remote:** add `dtoverlay=gpio-ir,gpio_pin=26` to `config.txt`, reboot, then
`sudo systemctl enable --now es9018k2m-ir`. Volume up, volume down and mute keys change the
DAC. The kernel's default keymap suits RC-6 MCE remotes; for another remote, read its codes
with `sudo ir-keytable -s rc0 -p all -t` and
[load a keymap](https://manpages.debian.org/trixie/ir-keytable/ir-keytable.1.en.html) that
maps them to `KEY_VOLUMEUP`, `KEY_VOLUMEDOWN` and `KEY_MUTE`. A player that sets the mixer
itself, such as AirPlay, overrides the remote when it next changes the volume.

## Limit the volume

The module parameter `max_volume_db` caps the mixer for every program, for example below the
RCA clipping point:

    echo 'options es9018k2m max_volume_db=-6' | sudo tee /etc/modprobe.d/es9018k2m.conf

Reboot to apply it. It limits the DAC's volume control only; the default is no limit.

## Tools

`dacctl`, `firgen` (custom filter generator) and `upsample` (software 8x upsampler) are Go
programs in [`tools/`](tools/). Release archives for Linux (arm64, amd64) and macOS (arm64) are on the
releases page, with `SHA256SUMS`; or build them with `go build` in each directory.

## Status

| Verified on a Pi 4B (kernel 6.18) | Not yet verified |
|---|---|
| Driver loads, card appears, mixer controls work | Sound of the custom filters (assumptions A1 to A3 in [docs/filters.md](docs/filters.md)) |
| Custom filter load path: `sharp-44` and `nos-44` load without errors | Whether bypassing the oversampling filter with `upsample` sounds right |
| A 1 kHz tone plays through `sharp` and the DAC stays locked | Output level and impedance (see [docs/hardware.md](docs/hardware.md)) |
| The DAC locks at 352.8 and 384 kHz (silent stream) | The IR service with a real remote (tested with injected key events) |

The volume starts at -64 dB when the driver loads. Raise it with `alsamixer`.

## Bypassing the chip's oversampling filter

The "Oversampling Filter Switch" mixer control turns the chip's own 8x filter off. The
datasheet says the input must then already be oversampled 8x (352.8 or 384 kHz).
`tools/upsample` does that in software: a 1024-tap Kaiser filter, flat to 0.01 dB up to
20 kHz and at least 110 dB down at the images (checked by `go test`).

    cd tools/upsample && go build
    amixer -c es9018k2mdac cset name='Oversampling Filter Switch' off
    some-source | ./upsample -rate 44100 -format S16_LE | \
        aplay -D hw:es9018k2mdac -t raw -f S32_LE -r 352800 -c 2

Rates 44.1, 48, 88.2, 96, 176.4 and 192 kHz are accepted. Turn the switch back on for
anything not upsampled: while it is off, the driver refuses to play below 352.8 kHz. The Pi's I2S clock does run at 352.8 and 384 kHz: with silent
streams the DAC locked and measured 352841 and 384044 Hz. Untested: how it sounds.

## The board

![Annotated top view](images/board-annotated.jpg)

More views are in [`images/`](images/): top, bottom, fitted to a Pi, and a close-up of the
RCA output resistors and the clock. The `board-*-NNNN` photos are of the real board; the
rest are vendor product photos, kept here to identify the board; they belong to their owners.
Labelled close-ups of the real board are listed in [hardware notes](docs/hardware.md#photos).

What the photos show, and what it means for the driver:

- The RCA outputs come straight from the ES9018K2M through MELF resistor and capacitor
  pairs. There is no output op-amp, so the DAC's full-scale output reaches the RCA sockets
  (about 2.2 Vrms from the datasheet's 3.05 Vp-p per pin at 3.3 V). Audio Science Review
  measured 2.3 V at 0 dBFS, clipping, and a clean output 6 dB lower. Keep the volume
  below about -6 dB when using the RCA outputs.
- The headphone jack has its own TPA6133A2 amplifier, with no I2C or GPIO control.
- The 100 MHz oscillator is on the board, so the DAC reclocks the Pi's audio asynchronously.
  The narrowest DPLL bandwidth rejects the most Pi clock noise.
- Audio Science Review measured clipping at 0 dBFS; [what that means and what is still
  unproven](docs/asr-review.md).
- An infrared receiver sits next to the header; it is not part of the sound path.

## Mixer controls

`amixer -c es9018k2mdac` or `alsamixer -c es9018k2mdac`. Defaults are the chip's own,
except the volume and the DPLL bandwidth, which starts at its narrowest (the lowest jitter
in measurements, with lock held at every rate). `alsactl store` keeps your settings across reboots.

| Control | What it does |
|---|---|
| Digital | Volume (0 to -127.5 dB, per channel) and mute |
| DSP Filter Shape | Fast roll-off, slow roll-off or minimum phase |
| IIR Filter, IIR Filter Bandwidth | Output low-pass filter |
| Deemphasis | For old pre-emphasised recordings; leave Off otherwise |
| Channel Mode | Stereo, swapped, or one channel to both outputs |
| Phase Invert | Invert polarity per output |
| DPLL Bandwidth | Jitter rejection: lower rejects more. Starts at 0, the narrowest; raise it only if you hear dropouts |
| Volume Ramp Time | How slowly volume changes and mutes fade |
| Lock Loss Mute | Mute if the DAC loses the incoming clock |
| Automute Time, Threshold, Ramp Down | Mute on silence (time 0 = off) |
| Lock Loss Output Low, Soft Start Time | Force the outputs low on lost lock; length of the start/stop ramp (0 to 20) |
| THD Compensation and coefficients | Distortion trim; needs measuring equipment |
| Custom Filter Switch, Even Stage 2, Stage 1/2 Coefficients | Your own oversampling filter (see below) |
| GPIO1 Function, GPIO2 Function | What the two GPIO pins signal; the board may wire them to LEDs |
| DAC Locked, DAC Automuted, DAC Measured Sample Rate | Read-only status |

### Custom oversampling filter

Ready-made filters (apodizing, sharp, minimum-phase, NOS-like) are in [`filters/`](filters/); see [docs/filters.md](docs/filters.md). They are experimental.

The chip's FIR filter has two stages. Each coefficient is 24 bits, sent as three bytes,
least significant byte first:

- `Custom Filter Stage 1 Coefficients`: 128 coefficients, 384 bytes
- `Custom Filter Stage 2 Coefficients`: 16 coefficients, 48 bytes. Only the first 14 are
  used, mirrored about the 14th. `Custom Filter Even Stage 2 Switch` picks 28 taps (on)
  or 27 taps (off).

```
amixer -c es9018k2mdac cset name='Custom Filter Stage 1 Coefficients' 0x00,0x00,0x00,...
amixer -c es9018k2mdac cset name='Custom Filter Stage 2 Coefficients' ...
amixer -c es9018k2mdac cset name='Custom Filter Switch' on
```

Load both stages before turning the switch on. The coefficient RAM is empty after power
on, and the chip cannot read it back, so the driver keeps a copy for `cget` and loads
nothing by itself. Reload after every reboot. The outputs are muted for about a second
while a stage loads. A bad filter gives noise or distortion, so keep the volume low the
first time. The V-revision chip is required.

Not implemented: the DAC as I2S clock master (the 100 MHz oscillator cannot make
standard sample rates that way), DSD and S/PDIF input. Master trim only lowers the level, so the volume
control already covers it.
