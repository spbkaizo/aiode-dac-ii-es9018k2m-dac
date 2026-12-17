# firgen

Generates loader scripts for the ES9018K2M custom oversampling filters. The scripts are
written to `filters/` at the top of the repository. Read [`docs/filters.md`](../../docs/filters.md)
first: the coefficient scaling and the stage split are assumptions, not documented by ESS.

    cd tools/firgen
    go test ./...
    go run . -rate 44100 -out ../../filters
    go run . -rate 48000 -out ../../filters

| Option | Default | Meaning |
|---|---|---|
| `-rate` | 44100 | Input rate family: 44100 (44.1, 88.2, 176.4 kHz) or 48000 (48, 96, 192 kHz) |
| `-gain` | -0.5 | Gain in dB applied to each of the two stages; the default matches the built-in level (`docs/filters.md`) |
| `-out` | `filters` | Output directory |

It writes one script per filter (`apodizing`, `sharp`, `minphase`, `nos`) and prints the
predicted response at a few frequencies. The prediction is the model's, not a measurement.

The filter designs are in `design.go` (`designs`). To add one, add an entry there with a
128-tap stage 1 and the first 14 values of stage 2, then add a test in `design_test.go`.
Files in `filters/` are generated: change the tool and regenerate, do not edit them.
