
# es9018k2m kernel module

Based on information freely available from the internet and prior code.

Targets Raspberry Pi kernels 6.1 and later. `es9018k2m.c` drives the DAC chip;
the sound card itself is the kernel's `simple-audio-card`, described in the overlay.

## Install

DKMS rebuilds the modules after each kernel update. Run as root from this directory:

1. `apt install dkms device-tree-compiler linux-headers-rpi-v8`
2. `dkms install .`
3. `make dtbs install_dtb`
4. Add `dtparam=i2c_arm=on` and `dtoverlay=es9018k2m-dac` to `/boot/firmware/config.txt`
5. Reboot

The volume starts at -64 dB when the driver loads. Raise it with `alsamixer`.

## Mixer controls

`amixer -c es9018k2mdac` or `alsamixer -c es9018k2mdac`. Defaults are the chip's own,
except the volume. `alsactl store` keeps your settings across reboots.

| Control | What it does |
|---|---|
| Digital | Volume (0 to -127.5 dB, per channel) and mute |
| DSP Filter Shape | Fast roll-off, slow roll-off or minimum phase |
| IIR Filter, IIR Filter Bandwidth | Output low-pass filter |
| Deemphasis | For old pre-emphasised recordings; leave Off otherwise |
| Channel Mode | Stereo, swapped, or one channel to both outputs |
| Phase Invert | Invert polarity per output |
| DPLL Bandwidth | Jitter rejection: lower rejects more; raise it if you hear dropouts |
| Volume Ramp Time | How slowly volume changes and mutes fade |
| Lock Loss Mute | Mute if the DAC loses the incoming clock |
| Automute Time, Threshold, Ramp Down | Mute on silence (time 0 = off) |
| THD Compensation and coefficients | Distortion trim; needs measuring equipment |
| DAC Locked, DAC Automuted, DAC Measured Sample Rate | Read-only status |

Not implemented: the DAC as I2S clock master (the 100 MHz oscillator cannot make
standard sample rates that way), DSD, S/PDIF input and custom filter coefficients.
