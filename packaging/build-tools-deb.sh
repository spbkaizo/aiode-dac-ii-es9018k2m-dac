#!/bin/sh
# Build es9018k2m-tools_<version>_<arch>.deb.
# Usage: packaging/build-tools-deb.sh <version> <arm64|armhf|amd64> [outdir]
# Needs go and dpkg-deb.
set -eu

VERSION=${1:?usage: build-tools-deb.sh <version> <arch> [outdir]}
ARCH=${2:?usage: build-tools-deb.sh <version> <arch> [outdir]}
OUT=${3:-dist}
ROOT=$(cd "$(dirname "$0")/.." && pwd)
PKG=es9018k2m-tools

case $ARCH in
arm64 | amd64) GOARCH=$ARCH ;;
armhf) GOARCH=arm ;;
*) echo "unsupported architecture $ARCH" >&2; exit 2 ;;
esac

STAGE=$(mktemp -d)
trap 'rm -rf "$STAGE"' EXIT
chmod 0755 "$STAGE"

install -d "$STAGE/DEBIAN" "$STAGE/usr/bin" "$STAGE/etc/es9018k2m" \
	"$STAGE/usr/lib/systemd/system" "$STAGE/usr/share/es9018k2m/filters" \
	"$STAGE/usr/share/doc/$PKG"

mkdir -p "$OUT"
OUT=$(cd "$OUT" && pwd)

for tool in dacctl firgen upsample; do
	(cd "$ROOT/tools/$tool" &&
		CGO_ENABLED=0 GOOS=linux GOARCH=$GOARCH GOARM=7 \
			go build -trimpath -ldflags=-s -o "$STAGE/usr/bin/$tool" .)
	chmod 0755 "$STAGE/usr/bin/$tool"
done

install -m 0755 "$ROOT"/filters/*.sh "$STAGE/usr/share/es9018k2m/filters/"
install -m 0644 "$ROOT/packaging/tools/dacctl.conf" "$STAGE/etc/es9018k2m/"
install -m 0644 "$ROOT"/packaging/tools/*.service "$STAGE/usr/lib/systemd/system/"
install -m 0644 "$ROOT/LICENSE" "$STAGE/usr/share/doc/$PKG/copyright"
install -m 0644 "$ROOT/packaging/tools/conffiles" "$STAGE/DEBIAN/"

sed -e "s/@VERSION@/$VERSION/" -e "s/@ARCH@/$ARCH/" \
	"$ROOT/packaging/tools/control" > "$STAGE/DEBIAN/control"
chmod 0644 "$STAGE/DEBIAN/control"
for s in postinst prerm postrm; do
	install -m 0755 "$ROOT/packaging/tools/$s" "$STAGE/DEBIAN/$s"
done

dpkg-deb --root-owner-group --build "$STAGE" "$OUT/${PKG}_${VERSION}_${ARCH}.deb"
