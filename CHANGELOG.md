# Changelog

All notable changes. Format follows [Keep a Changelog](https://keepachangelog.com/); versions
follow [Semantic Versioning](https://semver.org/).

## [Unreleased]

## [0.1.0] - 2026-12-02

### Added
- GitHub Actions CI: Go tests and formatting, generated-filter drift check, shellcheck,
  device-tree build, kernel module build against Raspberry Pi kernels 6.1 to 6.18, and a
  Debian package build.
- Release workflow: `es9018k2m-dkms` .deb, `firgen` and `upsample` binaries, checksums, and a
  signed APT repository.
- GPL-2.0 `LICENSE`, SPDX headers, contributing guide, issue and pull request templates.
- ASoC codec driver for the ES9018K2M on the Aoide DAC II, with ALSA mixer controls for
  volume, filters, de-emphasis, routing, DPLL, automute, THD compensation and GPIO.
- Programmable oversampling filter loader, the filter-bypass switch, and a software 8x upsampler.
- `firgen` custom filter generator and the `filters/` loader scripts (experimental).
- Device-tree overlay, DKMS configuration, getting started guide and hardware notes.

### Fixed
- Race between the filter loader and the Custom Filter Switch.
