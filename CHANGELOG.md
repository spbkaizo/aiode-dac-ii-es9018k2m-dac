# Changelog

All notable changes. Format follows [Keep a Changelog](https://keepachangelog.com/); versions
follow [Semantic Versioning](https://semver.org/).

## [Unreleased]

## [0.6.0] - 2026-12-17

### Added
- `dacctl filter restore` also applies `volume` and `set <control> = <value>` lines from
  `dacctl.conf` at boot, after the saved mixer state.
- The web page says when the system is read-only and changes will not survive a reboot.

## [0.5.0] - 2026-12-17

### Added
- Web page: what is playing, the name of the loaded custom filter, and forms for the other
  mixer settings.

### Fixed
- `dacctl` can set negative THD coefficients.

## [0.4.0] - 2026-12-17

### Added
- `dacctl web` and `es9018k2m-web.service`: a control page for a browser, off by default.

### Changed
- The driver refuses playback below 352.8 kHz while "Oversampling Filter Switch" is off.

### Fixed
- The custom filters played about 24 dB quieter than the built-in filter. They now match it.
- THD coefficient and measured sample rate accesses no longer interleave between programs.

## [0.3.0] - 2026-12-03

### Added
- `dacctl preset vendor|default`: the sound settings of the board maker's driver, or the
  chip's own. `dacctl status` also shows THD compensation and the automute time.

## [0.2.0] - 2026-12-02

### Added
- `es9018k2m-tools` package with `dacctl`: status, volume, filter loading and A/B switching,
  test tones, and volume and mute keys from the infrared receiver.
- `es9018k2m-filter.service` loads the filter named in `/etc/es9018k2m/dacctl.conf` at boot.
- Module parameter `max_volume_db` caps the volume for every program.
- CI test that installs, upgrades and removes the packages with a vfat boot partition.

### Changed
- GitHub Actions moved to current major versions.

## [0.1.1] - 2026-12-02

### Fixed
- The .deb failed to install where the overlay already existed on the vfat boot partition.
  The overlay now ships under `/usr/lib/es9018k2m-dkms` and is copied into place on install.
- The package now builds the module for every installed kernel with headers, not only the
  running one.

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
