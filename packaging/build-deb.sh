#!/bin/sh
# Build es9018k2m-dkms_<version>_all.deb.  Usage: packaging/build-deb.sh <version> [outdir]
# Needs dpkg-deb and dtc.  The version is the release tag without the leading "v".
set -eu

VERSION=${1:?usage: build-deb.sh <version> [outdir]}
OUT=${2:-dist}
ROOT=$(cd "$(dirname "$0")/.." && pwd)
PKG=es9018k2m-dkms
STAGE=$(mktemp -d)
trap 'rm -rf "$STAGE"' EXIT

SRC=$STAGE/usr/src/es9018k2m-$VERSION
install -d "$SRC" "$STAGE/DEBIAN" "$STAGE/usr/lib/$PKG" \
	"$STAGE/usr/share/doc/$PKG/examples"

# DKMS source tree; the tag is the one source of truth for the version
install -m 0644 "$ROOT/es9018k2m.c" "$ROOT/es9018k2m.h" "$ROOT/Makefile" "$SRC/"
sed "s/^PACKAGE_VERSION=.*/PACKAGE_VERSION=\"$VERSION\"/" "$ROOT/dkms.conf" > "$SRC/dkms.conf"
chmod 0644 "$SRC/dkms.conf"

# postinst copies the overlay to the boot partition.  dpkg cannot own files there:
# it is vfat, so the hard-link backup dpkg makes before replacing a file fails.
dtc -@ -I dts -O dtb -o "$STAGE/usr/lib/$PKG/es9018k2m-dac.dtbo" \
	"$ROOT/es9018k2m-dac-overlay.dts"
chmod 0644 "$STAGE/usr/lib/$PKG/es9018k2m-dac.dtbo"

# Not installed as /etc/asound.conf: it would make the DAC the default card for everyone
install -m 0644 "$ROOT/asound.conf" "$STAGE/usr/share/doc/$PKG/examples/asound.conf"
install -m 0644 "$ROOT/LICENSE" "$STAGE/usr/share/doc/$PKG/copyright"

sed "s/@VERSION@/$VERSION/" "$ROOT/packaging/debian/control" > "$STAGE/DEBIAN/control"
for s in postinst prerm postrm; do
	sed "s/@VERSION@/$VERSION/" "$ROOT/packaging/debian/$s" > "$STAGE/DEBIAN/$s"
	chmod 0755 "$STAGE/DEBIAN/$s"
done

mkdir -p "$OUT"
dpkg-deb --root-owner-group --build "$STAGE" "$OUT/${PKG}_${VERSION}_all.deb"
