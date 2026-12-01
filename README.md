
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
| Lock Loss Output Low, Soft Start Time | Force the outputs low on lost lock; length of the start/stop ramp (0 to 20) |
| THD Compensation and coefficients | Distortion trim; needs measuring equipment |
| Custom Filter Switch, Even Stage 2, Stage 1/2 Coefficients | Your own oversampling filter (see below) |
| GPIO1 Function, GPIO2 Function | What the two GPIO pins signal; the board may wire them to LEDs |
| DAC Locked, DAC Automuted, DAC Measured Sample Rate | Read-only status |

### Custom oversampling filter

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
standard sample rates that way), DSD, S/PDIF input, and bypassing the oversampling filter
(it needs an external 8x oversampler). Master trim only lowers the level, so the volume
control already covers it.
