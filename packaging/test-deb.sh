#!/bin/sh
# Install, upgrade and remove both packages with a vfat boot partition, as on a
# Pi.  DESTRUCTIVE: for a throwaway Linux machine such as a CI runner, as root.
# Usage: packaging/test-deb.sh <old.deb dir> <new.deb dir>
# Each directory holds one es9018k2m-dkms and one es9018k2m-tools package.
set -eux

OLD=${1:?usage: test-deb.sh <old dir> <new dir>}
NEW=${2:?usage: test-deb.sh <old dir> <new dir>}
[ "${CI:-}" = true ] || { echo "refusing to run outside CI" >&2; exit 2; }

IMG=$(mktemp)
truncate -s 64M "$IMG"
mkfs.vfat "$IMG"
mkdir -p /boot/firmware
mount -o loop "$IMG" /boot/firmware
trap 'umount /boot/firmware; rm -f "$IMG"' EXIT
mkdir /boot/firmware/overlays

DTBO=/boot/firmware/overlays/es9018k2m-dac.dtbo
# A file left by an earlier manual install: version 0.1.0 failed on this
echo stale > "$DTBO"

# The Raspberry Pi header packages do not exist here, hence --force-depends
dpkg --force-depends -i "$OLD"/*.deb
cmp "$DTBO" /usr/lib/es9018k2m-dkms/es9018k2m-dac.dtbo
echo 'filter = sharp-44' >> /etc/es9018k2m/dacctl.conf

dpkg --force-depends --force-confold -i "$NEW"/*.deb
cmp "$DTBO" /usr/lib/es9018k2m-dkms/es9018k2m-dac.dtbo
grep -qx 'filter = sharp-44' /etc/es9018k2m/dacctl.conf
dkms status es9018k2m | grep -q .
dacctl filter list | grep -qx sharp-44

dpkg --purge es9018k2m-tools es9018k2m-dkms
test ! -e "$DTBO"
test ! -e /usr/bin/dacctl
test ! -e /etc/es9018k2m/dacctl.conf
test -z "$(dkms status es9018k2m)"
