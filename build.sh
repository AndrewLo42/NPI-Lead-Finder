#!/bin/bash
# Builds Lead Finder for Mac and Windows from the Go code in leadfinder/:
#   dist/Lead Finder for Mac.zip       Lead Finder.app (Apple Silicon + Intel, macOS 12+)
#   dist/Lead Finder for Windows.zip   Lead Finder.exe (64-bit Windows 10/11, also ARM PCs)
# Each zip includes its own "How to install" instructions.
#
# Needs: Go (https://go.dev/dl), Apple's lipo + codesign (Xcode Command Line Tools),
#        go-winres for the Windows icon (installed automatically on first run).
# Usage:  ./build.sh  [path-to-go-binary]
set -euo pipefail
cd "$(dirname "$0")"
GO="${1:-go}"
VERSION="2.1.0"
WINRES="$("$GO" env GOPATH)/bin/go-winres"
[ -x "$WINRES" ] || "$GO" install github.com/tc-hib/go-winres@latest
[ -f LeadFinder.png ] && [ -f LeadFinder.icns ] || { echo "Icon missing: run make_icon.py (needs Pillow)"; exit 1; }

rm -rf dist && mkdir -p dist/tmp
cp ui.html leadfinder/ui.html                     # the search screen is built into the program

(
  cd leadfinder
  "$GO" test ./...                                # name-formatting checks
  "$WINRES" simply --icon ../LeadFinder.png --manifest gui --arch amd64 \
    --product-name "Lead Finder" --file-description "Home Health & Hospice Lead Finder" \
    --product-version "$VERSION" --file-version "$VERSION" --original-filename "Lead Finder.exe"
  FLAGS=(-trimpath -ldflags "-s -w")
  GOOS=darwin GOARCH=arm64 CGO_ENABLED=0 "$GO" build "${FLAGS[@]}" -o ../dist/tmp/lf-arm64 .
  GOOS=darwin GOARCH=amd64 CGO_ENABLED=0 "$GO" build "${FLAGS[@]}" -o ../dist/tmp/lf-amd64 .
  GOOS=windows GOARCH=amd64 CGO_ENABLED=0 "$GO" build -trimpath -ldflags "-H=windowsgui -s -w" \
    -o "../dist/Lead Finder for Windows/Lead Finder.exe" .
)

# ---- Mac app bundle
APP="dist/Lead Finder for Mac/Lead Finder.app"
mkdir -p "$APP/Contents/MacOS" "$APP/Contents/Resources"
lipo -create -output "$APP/Contents/MacOS/Lead Finder" dist/tmp/lf-arm64 dist/tmp/lf-amd64
cp LeadFinder.icns "$APP/Contents/Resources/LeadFinder.icns"
cat > "$APP/Contents/Info.plist" <<PLIST
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>CFBundleName</key><string>Lead Finder</string>
  <key>CFBundleDisplayName</key><string>Lead Finder</string>
  <key>CFBundleExecutable</key><string>Lead Finder</string>
  <key>CFBundleIdentifier</key><string>com.leadfinder.npi</string>
  <key>CFBundleIconFile</key><string>LeadFinder</string>
  <key>CFBundlePackageType</key><string>APPL</string>
  <key>CFBundleShortVersionString</key><string>$VERSION</string>
  <key>CFBundleVersion</key><string>$VERSION</string>
  <key>LSMinimumSystemVersion</key><string>12.0</string>
  <!-- No Dock icon: the app lives in the browser and quits by itself -->
  <key>LSUIElement</key><true/>
  <key>NSHighResolutionCapable</key><true/>
</dict>
</plist>
PLIST
codesign --force --sign - "$APP"
cp "How to install Lead Finder.txt" "dist/Lead Finder for Mac/"
(cd dist && ditto -c -k --keepParent "Lead Finder for Mac" "Lead Finder for Mac.zip")

# ---- Windows zip (Notepad prefers CRLF line endings)
sed 's/$/\r/' "How to install Lead Finder (Windows).txt" > "dist/Lead Finder for Windows/How to install Lead Finder.txt"
(cd dist && zip -qr "Lead Finder for Windows.zip" "Lead Finder for Windows")

rm -rf dist/tmp
echo "Built: dist/Lead Finder for Mac.zip  and  dist/Lead Finder for Windows.zip"
