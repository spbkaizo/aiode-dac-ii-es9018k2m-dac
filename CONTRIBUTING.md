# Contributing

Bug reports and patches are welcome. This is a hobby driver for one board, so please
include the details below.

## Reporting a bug

Open an issue and include: `uname -r`, the output of `dmesg | grep -i es9018`, what you
played and how, and `amixer -c es9018k2mdac contents`.

## Building

On a Raspberry Pi (or any machine with the kernel headers):

    sudo apt install dkms device-tree-compiler linux-headers-rpi-v8
    make            # builds es9018k2m.ko against the running kernel
    make dtbs       # compiles the overlay

The Go tools need Go 1.22 or later:

    cd tools/dacctl && go vet ./... && go test ./...
    cd tools/firgen && go vet ./... && go test ./...
    cd tools/upsample && go vet ./... && go test ./...

## Rules of the road

- `filters/*.sh` are generated. Change `tools/firgen` and regenerate
  (`go run . -rate 44100 -out ../../filters`, then `-rate 48000`); CI fails if the files drift.
- Kernel code follows the kernel coding style; `scripts/checkpatch.pl --no-tree -f es9018k2m.c`
  should be quiet.
- Say whether a change was tested on hardware. Claims in `docs/` should say what was measured
  and what is assumed.
- Sign off your commits (`git commit -s`). The project is GPL-2.0-only.
