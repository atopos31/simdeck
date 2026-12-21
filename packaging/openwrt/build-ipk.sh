#!/usr/bin/env bash
set -euo pipefail

# Builds a self-contained OpenWrt .ipk package (aarch64_generic) from dist/simdeck-linux-arm64.
# For OpenWrt 25.x apk-tools native .apk packaging, run `apk mkpkg` on an Alpine/OpenWrt host
# or use the GitHub Actions workflow (.github/workflows/release.yml).

ROOT_DIR="$(cd "$(dirname "$0")/../.." && pwd)"
VERSION="${1:-0.1.0}"
ARCH="aarch64_generic"
BIN="$ROOT_DIR/dist/simdeck-linux-arm64"

if [[ ! -f "$BIN" ]]; then
  echo "error: missing $BIN (run 'make build-arm64' first)" >&2
  exit 1
fi

STAGE="$(mktemp -d)"
trap 'rm -rf "$STAGE"' EXIT

DATA_DIR="$STAGE/data"
CTRL_DIR="$STAGE/control"
mkdir -p \
  "$DATA_DIR/usr/bin" \
  "$DATA_DIR/etc/init.d" \
  "$DATA_DIR/etc/config" \
  "$DATA_DIR/usr/share/luci/menu.d" \
  "$DATA_DIR/www/luci-static/resources/view/simdeck" \
  "$CTRL_DIR"

install -m 0755 "$BIN" "$DATA_DIR/usr/bin/simdeck"
install -m 0755 "$ROOT_DIR/packaging/openwrt/files/simdeck.init" "$DATA_DIR/etc/init.d/simdeck"
install -m 0644 "$ROOT_DIR/packaging/openwrt/files/simdeck.config" "$DATA_DIR/etc/config/simdeck"
install -m 0644 "$ROOT_DIR/packaging/openwrt/files/luci-app-simdeck.json" "$DATA_DIR/usr/share/luci/menu.d/luci-app-simdeck.json"
install -m 0644 "$ROOT_DIR/packaging/openwrt/files/luci-simdeck-view.js" "$DATA_DIR/www/luci-static/resources/view/simdeck/index.js"

cat > "$CTRL_DIR/control" <<EOF
Package: simdeck
Version: ${VERSION}-1
Depends: ca-bundle
Section: net
Architecture: ${ARCH}
Maintainer: atopos31
Description: Pure-Go SGP.22 eSIM manager & Starlink-style cellular dashboard for mu300-linux OpenWrt
EOF

cat > "$CTRL_DIR/conffiles" <<EOF
/etc/config/simdeck
EOF

cat > "$CTRL_DIR/postinst" <<'EOF'
#!/bin/sh
[ -n "${IPKG_INSTROOT}" ] && exit 0
/etc/init.d/simdeck enable
/etc/init.d/simdeck restart
rm -f /tmp/luci-indexcache*
exit 0
EOF
chmod 0755 "$CTRL_DIR/postinst"

cat > "$CTRL_DIR/prerm" <<'EOF'
#!/bin/sh
[ -n "${IPKG_INSTROOT}" ] && exit 0
/etc/init.d/simdeck stop
/etc/init.d/simdeck disable
exit 0
EOF
chmod 0755 "$CTRL_DIR/prerm"

printf '2.0\n' > "$STAGE/debian-binary"
COPYFILE_DISABLE=1 tar -czf "$STAGE/data.tar.gz" -C "$DATA_DIR" .
COPYFILE_DISABLE=1 tar -czf "$STAGE/control.tar.gz" -C "$CTRL_DIR" .

OUT="$ROOT_DIR/dist/simdeck_${VERSION}-1_${ARCH}.ipk"
COPYFILE_DISABLE=1 tar -czf "$OUT" -C "$STAGE" ./debian-binary ./control.tar.gz ./data.tar.gz
echo "Built $OUT ($(du -h "$OUT" | cut -f1))"
