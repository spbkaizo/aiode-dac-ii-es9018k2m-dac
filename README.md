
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
