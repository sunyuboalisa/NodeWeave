#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")/../.."
v=$(tr -d '\r\n' < client/VERSION)
app=build/NodeWeave.app
bin=$app/Contents/MacOS
mkdir -p "$bin" "$app/Contents/Resources"
export MACOSX_DEPLOYMENT_TARGET=13.0
export CGO_LDFLAGS='-framework UniformTypeIdentifiers'
for arch in arm64 amd64; do
  CGO_ENABLED=1 GOARCH=$arch go build -trimpath -tags desktop,production -o "build/gui-$arch" ./client
  CGO_ENABLED=0 GOARCH=$arch go build -trimpath -o "build/daemon-$arch" ./client/cmd/netdockd
done
lipo -create build/gui-{arm64,amd64} -output "$bin/NodeWeave"
lipo -create build/daemon-{arm64,amd64} -output "$bin/netdockd"
cat > "$app/Contents/Info.plist" <<EOF
<?xml version="1.0" encoding="UTF-8"?>
<plist version="1.0"><dict>
<key>CFBundleExecutable</key><string>NodeWeave</string>
<key>CFBundleIdentifier</key><string>com.sunyuboalisa.nodeweave</string>
<key>CFBundleName</key><string>NodeWeave</string>
<key>CFBundlePackageType</key><string>APPL</string>
<key>CFBundleShortVersionString</key><string>$v</string>
<key>CFBundleVersion</key><string>$v</string>
<key>NSHighResolutionCapable</key><true/>
<key>NSLocalNetworkUsageDescription</key><string>Connect to devices in your virtual network.</string>
</dict></plist>
EOF
plutil -lint "$app/Contents/Info.plist"
codesign --force --sign - "$bin/netdockd"
codesign --force --sign - "$app"
codesign --verify --strict --deep "$app"
ditto -c -k --keepParent "$app" "build/NodeWeave-$v-macos-universal.zip"
