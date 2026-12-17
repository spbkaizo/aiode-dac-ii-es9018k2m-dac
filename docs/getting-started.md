# Getting started

This gets an Aoide DAC II (ES9018K2M) HAT playing on a Raspberry Pi. Pick the section
that matches your software.

| You run | Section | Status |
|---|---|---|
| Raspberry Pi OS (Debian Trixie) | [Raspberry Pi OS](#raspberry-pi-os-tested) | Tested on a Pi 4B |
| Volumio | [Volumio](#volumio-not-tested-with-this-driver) | Not tested with this driver |
| Anything else with a Pi kernel 6.1+ | Follow the Raspberry Pi OS steps | Untested |

## What you need

- The HAT, seated on the Pi's 40-pin header. The pins and the I2C bus must line up: the
  driver talks to the chip at I2C address `0x48` on bus 1.
- A Pi running a 64-bit kernel, 6.1 or later (only a Pi 4B has been tried; other 64-bit Pis
  with the 40-pin header may work).
- A network connection for the install (packages and the clone).

## Raspberry Pi OS (tested)

Run as root on the Pi.

**Quick way:** `apt install ./es9018k2m-dkms_*.deb` (from the
[releases page](https://github.com/spbkaizo/aiode-dac-ii-es9018k2m-dac/releases)) does steps 1
to 4 below; then do steps 5 and 6. The package's postinst prints the two `config.txt` lines.
The manual steps follow.

1. Install the build tools and kernel headers:
   `apt install git dkms device-tree-compiler linux-headers-rpi-v8`
2. Get the code:
   `git clone https://github.com/spbkaizo/aiode-dac-ii-es9018k2m-dac && cd aiode-dac-ii-es9018k2m-dac`
3. Build and install the kernel module (DKMS rebuilds it after kernel updates):
   `dkms install .`
4. Build and install the device-tree overlay: `make dtbs install_dtb`
5. Add these two lines to `/boot/firmware/config.txt`:
   ```
   dtparam=i2c_arm=on
   dtoverlay=es9018k2m-dac
   ```
6. Reboot: `reboot`

If the Pi's headphone jack is also enabled, set `dtparam=audio=off` so the DAC is the only
card (otherwise card numbers shift).

### Check it works

```
aplay -l
```
should list a card called `es9018k2mdac`. Then:

```
amixer -c es9018k2mdac
```
should list the controls. If the driver loaded but nothing appears, check `dmesg | grep -i es9018`.

### Make it the default card

Copy `asound.conf` from this repo to `/etc/asound.conf`:

```
cp asound.conf /etc/asound.conf
```

### Set a safe volume, then play

The DAC starts quiet (-64 dB). **Raise the volume slowly, with the amplifier or headphones
at a low level first.** The line output is a full-scale 2 V-class signal and clips at 0 dBFS
(see [`asr-review.md`](asr-review.md)).

```
alsamixer -c es9018k2mdac
```
or set it directly (the control is 0 to 255, each step 0.5 dB, 255 = 0 dB):

```
amixer -c es9018k2mdac cset name='Digital Playback Volume' 200,200
```

Play a test tone or file:

```
speaker-test -D hw:es9018k2mdac -c 2 -t sine -f 440
```

`DAC Locked` and `DAC Measured Sample Rate` (read-only controls) show whether the chip is
receiving a clock and what rate it measures.

### Make settings survive reboots

`alsa-restore` stores the mixer state at shutdown and restores it at boot, so run
`alsactl store` once after you set things up. Note this overrides the driver's defaults on
the next boot.

### Tools, volume limit and remote

The optional `es9018k2m-tools` package adds `dacctl` (status, volume, filters, test tones),
loading a filter at boot and infrared volume keys. The driver can also cap the volume for
every program. See [Control tools](../README.md#control-tools) and
[Limit the volume](../README.md#limit-the-volume).

### AirPlay

shairport-sync works with this card. A minimal `/etc/shairport-sync.conf`:

```
alsa = {
  output_device = "hw:es9018k2mdac";
  mixer_control_name = "Digital";
};
general = {
  volume_max_db = -6.0;
  volume_range_db = 60;
};
```

`volume_max_db = -6` stops the player's volume going above -6 dBFS, which avoids the
full-scale clipping on the RCA output. Raise it only if your amplifier can't reach a
comfortable level otherwise.

### Settings you may want

All of the chip's features are mixer controls. The main ones, in `amixer -c es9018k2mdac`:
`DSP Filter Shape` (three filter shapes), `IIR Filter Bandwidth`, `Deemphasis`,
`DPLL Bandwidth` (the default is already the narrowest), `Channel Mode`, and
`Phase Invert Switch`. Custom filters (experimental) are in [`filters.md`](filters.md). See the controls table in the [README](../README.md).

## Volumio (not tested with this driver)

Volumio has its own built-in support for this HAT, so you may not need this repository at
all. Try that first:

1. In Volumio, open **Playback Options**, set **I2S DAC** to on, and choose **Aoide DAC II**
   as the DAC model. Geekworm's page for the board gives the same steps, and suggests
   trying "R-PIDAC" on Volumio 3 if that option is missing:
   [Geekworm DAC II wiki](https://wiki.geekworm.com/DAC_II).
2. Save, reboot, then select the DAC as the output device.
3. If the named model gives an ALSA error, one forum user found "Generic I2S device"
   worked instead
   ([forum thread](https://community.volumio.com/t/solved-failed-to-open-audio-output/1293)).
4. For hardware volume on Volumio 4 there is a third-party plugin for ES9018K2M HATs:
   [es9018k2m plugin](https://awesome.ecosyste.ms/projects/github.com%2Ffoonerd%2Fes9018k2m-plugin).

**When to use this driver on Volumio:** only if you want the extra controls (filter shapes,
custom FIR, DPLL bandwidth, GPIO, soft start). Volumio is a read-mostly appliance with its
own kernel, so DKMS may not be available and would need kernel headers matching Volumio's
kernel. That path has not been tried here. **Do not enable Volumio's Aoide DAC II overlay
and `dtoverlay=es9018k2m-dac` together**: both claim the same I2S bus and I2C address.

If you try it and it works (or doesn't), please open an issue with your Volumio version,
Pi model and `uname -r`.

## Other players

Anything that outputs to ALSA works once the card is visible. Examples:

- **MPD:** `audio_output { type "alsa" name "Aoide DAC" device "hw:es9018k2mdac" mixer_type "hardware" mixer_control "Digital" mixer_device "default" }`
- **Roon Bridge / RoPieee:** the card appears as an ALSA device. These images ship their own
  kernels, so the DKMS install may not work there (and the ASR review that tested the board
  used such a setup without this driver).

## Troubleshooting

| Symptom | Check |
|---|---|
| No `es9018k2mdac` in `aplay -l` | `dmesg \| grep -i es9018`; `ls /sys/bus/i2c/devices` should show `1-0048`; confirm `dtparam=i2c_arm=on` and the overlay line |
| `dkms install` fails | Kernel headers missing or not matching `uname -r`; install `linux-headers-rpi-v8` (64-bit) |
| Silent | Volume is -64 dB by default, and `alsactl` may have restored an old state; check `amixer -c es9018k2mdac` and `DAC Locked` |
| Very quiet through headphones | Raise `Digital Playback Volume`; the headphone jack has its own amplifier |
| Clipping at high volume | Lower the volume or use a lower `volume_max_db`; the line output clips at 0 dBFS |
| Playback fails with "Invalid argument" | `Oversampling Filter Switch` is off, so only 352.8 and 384 kHz are accepted; turn it on (`dmesg` says so) |
| Cracks or lost lock | `DAC Locked` goes off when the clock is lost; try a different DPLL Bandwidth value |

## Other docs

- [`asr-review.md`](asr-review.md): the Audio Science Review measurements and what they mean.
- [`filters.md`](filters.md): experimental custom oversampling filters and how to load them.
- [`hardware.md`](hardware.md): the reverse-engineered board layout and measurements so far.
- The repository's README: the full list of mixer controls and the custom filter loader.
