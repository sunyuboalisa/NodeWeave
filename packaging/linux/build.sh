#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")/../.."
mkdir -p build
pkg=$(mktemp -d)
trap 'rm -rf -- "$pkg"' EXIT
mkdir -p "$pkg"/{DEBIAN,usr/{bin,lib/{netdock,systemd/system},share/{applications,pixmaps}}}
mkdir -p "$pkg/usr/lib/x86_64-linux-gnu"
cc -Wall -O2 -shared -fPIC -Wl,-soname,libnss_netdock.so.2 -o "$pkg/usr/lib/x86_64-linux-gnu/libnss_netdock.so.2" packaging/linux/nss.c -lresolv
for hook in postinst prerm; do
 install -m755 packaging/linux/$hook "$pkg/DEBIAN/$hook"
 sed -i 's/\r$//' "$pkg/DEBIAN/$hook"
done
go build -trimpath -tags desktop,production,webkit2_41 -o "$pkg/usr/bin/netdock" ./client
CGO_ENABLED=0 go build -trimpath -o "$pkg/usr/lib/netdock/netdockd" ./client/cmd/netdockd
install -m644 packaging/linux/netdock@.* "$pkg/usr/lib/systemd/system/"
install -m644 packaging/linux/netdock.desktop "$pkg/usr/share/applications/"
install -m644 packaging/linux/netdock.png "$pkg/usr/share/pixmaps/"
cat > "$pkg/DEBIAN/control" <<EOF
Package: netdock
Version: 0.1.0-1
Architecture: amd64
Maintainer: NetDock <dev@netdock.local>
Depends: libwebkit2gtk-4.1-0, libgtk-3-0t64, iproute2, systemd, dbus, libglib2.0-0t64
Description: NetDock virtual network desktop client
EOF
dpkg-deb --root-owner-group --build "$pkg" build/netdock_0.1.0-1_amd64.deb
