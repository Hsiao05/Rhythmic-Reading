#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
VERSION="0.6.1"
OUT="$ROOT/outputs"

export PATH="$HOME/.local/go/bin:$PATH"

echo "==> [1/6] Verifying Rhythmic Reading Core $VERSION..."
if command -v node >/dev/null 2>&1; then
  (cd "$ROOT/core" && node tools/verify.cjs)
fi

echo "==> [2/6] Running Go test suite & cross-platform static vet..."
cd "$ROOT/app"
go test -v -timeout 30s ./...
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go vet ./...
CGO_ENABLED=0 GOOS=darwin  GOARCH=arm64 go vet ./...
CGO_ENABLED=0 GOOS=linux   GOARCH=amd64 go vet ./...

mkdir -p "$OUT/release"

echo "==> [3/6] Building Windows (amd64)..."
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build \
  -trimpath -ldflags="-s -w -H=windowsgui" \
  -o "$OUT/release/RhythmicReading-windows-amd64.exe" .
cp -f "$OUT/release/RhythmicReading-windows-amd64.exe" "$OUT/RhythmicReading.exe"

echo "==> [4/6] Building macOS (.app bundles for Apple Silicon arm64 & Intel amd64)..."
build_macos_app() {
  local arch="$1"
  local stage="$OUT/macos-$arch"
  local appdir="$stage/Rhythmic Reading.app"
  rm -rf "$stage"
  mkdir -p "$appdir/Contents/MacOS" "$appdir/Contents/Resources"

  CGO_ENABLED=0 GOOS=darwin GOARCH="$arch" go build \
    -trimpath -ldflags="-s -w" \
    -o "$appdir/Contents/MacOS/RhythmicReading" .
  chmod +x "$appdir/Contents/MacOS/RhythmicReading"
  cp -f "$ROOT/assets/icon.icns" "$appdir/Contents/Resources/AppIcon.icns"

  cat > "$appdir/Contents/Info.plist" <<PLIST
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>CFBundleDevelopmentRegion</key>
  <string>zh_CN</string>
  <key>CFBundleDisplayName</key>
  <string>Rhythmic Reading</string>
  <key>CFBundleExecutable</key>
  <string>RhythmicReading</string>
  <key>CFBundleIconFile</key>
  <string>AppIcon</string>
  <key>CFBundleIdentifier</key>
  <string>dev.rhythmicreading.app</string>
  <key>CFBundleInfoDictionaryVersion</key>
  <string>6.0</string>
  <key>CFBundleName</key>
  <string>Rhythmic Reading</string>
  <key>CFBundlePackageType</key>
  <string>APPL</string>
  <key>CFBundleSignature</key>
  <string>????</string>
  <key>CFBundleShortVersionString</key>
  <string>$VERSION</string>
  <key>CFBundleVersion</key>
  <string>$VERSION</string>
  <key>LSMinimumSystemVersion</key>
  <string>12.0</string>
  <key>NSAppleEventsUsageDescription</key>
  <string>用于在系统任意应用中捕获划选文字以开启 Rhythmic 速读。</string>
  <key>NSHighResolutionCapable</key>
  <true/>
</dict>
</plist>
PLIST

  if [ "$(uname -s)" = "Darwin" ] && command -v codesign >/dev/null 2>&1; then
    codesign --force --deep --sign - --timestamp=none "$appdir"
  else
    python3 "$ROOT/scripts/macos_adhoc_sign.py" "$appdir"
  fi

  python3 - "$stage" "$OUT/release/RhythmicReading-macos-$arch.zip" <<'PY'
import os, sys, zipfile
src, dst = sys.argv[1], sys.argv[2]
with zipfile.ZipFile(dst, "w", zipfile.ZIP_DEFLATED) as zf:
    for root, _, files in os.walk(src):
        for fn in sorted(files):
            full = os.path.join(root, fn)
            rel = os.path.relpath(full, src)
            zi = zipfile.ZipInfo(rel)
            st = os.stat(full)
            zi.external_attr = (st.st_mode & 0xFFFF) << 16
            with open(full, "rb") as f:
                zf.writestr(zi, f.read(), zipfile.ZIP_DEFLATED)
print("Packaged:", dst)
PY
  rm -rf "$stage"
}

build_macos_app arm64
build_macos_app amd64

echo "==> [5/6] Building Linux (amd64 & arm64)..."
for arch in amd64 arm64; do
  stage="$OUT/linux-$arch"
  rm -rf "$stage"
  mkdir -p "$stage"
  CGO_ENABLED=0 GOOS=linux GOARCH="$arch" go build \
    -trimpath -ldflags="-s -w" \
    -o "$stage/rhythmic-reading" .
  chmod +x "$stage/rhythmic-reading"
  cp -f "$ROOT/assets/icon-512.png" "$stage/rhythmic-reading.png"
  cp -f "$ROOT/README.md" "$ROOT/LICENSE" "$ROOT/NOTICE.md" "$stage/"
  cat > "$stage/rhythmic-reading.desktop" <<'DESK'
[Desktop Entry]
Type=Application
Name=Rhythmic Reading
Comment=Lightweight native bionic/rhythmic reader powered by Rhythmic Reading Core 0.6.1
Exec=rhythmic-reading %f
Icon=rhythmic-reading
Terminal=false
Categories=Office;Utility;TextTools;
DESK
  tar -czf "$OUT/release/RhythmicReading-linux-$arch.tar.gz" -C "$stage" .
  if [ "$arch" = "amd64" ]; then
    cp -f "$stage/rhythmic-reading" "$OUT/rhythmic-reading-linux-amd64"
  fi
  rm -rf "$stage"
done

echo "==> [6/6] Packaging Chrome extension & GitHub source archive..."
cd "$ROOT"
python3 - "$VERSION" <<'PY'
import os, sys, zipfile

ver = sys.argv[1]
out_rel = "outputs/release"

# 1. Chrome extension zip
ext_zip = os.path.join(out_rel, f"rhythmic-reading-chrome-{ver}.zip")
with zipfile.ZipFile(ext_zip, "w", zipfile.ZIP_DEFLATED) as zf:
    for root, _, files in os.walk("chrome-extension"):
        for fn in sorted(files):
            full = os.path.join(root, fn)
            rel = os.path.relpath(full, "chrome-extension")
            zf.write(full, rel)
print("Packaged:", ext_zip)

# 2. Clean GitHub repository source package (ready to push directly to GitHub)
src_zip = os.path.join(out_rel, f"RhythmicReading-{ver}-github-source.zip")
include_dirs = ["core", "app", "chrome-extension", "assets", "scripts", ".github"]
include_files = ["README.md", "LICENSE", "NOTICE.md", ".gitignore"]
prefix = f"RhythmicReading-{ver}"

with zipfile.ZipFile(src_zip, "w", zipfile.ZIP_DEFLATED) as zf:
    for fn in include_files:
        if os.path.isfile(fn):
            zf.write(fn, os.path.join(prefix, fn))
    for d in include_dirs:
        if not os.path.isdir(d):
            continue
        for root, _, files in os.walk(d):
            for fn in sorted(files):
                full = os.path.join(root, fn)
                rel = os.path.join(prefix, full)
                zi = zipfile.ZipInfo(rel)
                st = os.stat(full)
                zi.external_attr = (st.st_mode & 0xFFFF) << 16
                with open(full, "rb") as f:
                    zf.writestr(zi, f.read(), zipfile.ZIP_DEFLATED)
print("Packaged:", src_zip)
PY

cp -f "$OUT/release/rhythmic-reading-chrome-$VERSION.zip" "$OUT/rhythmic-reading-chrome.zip"
rm -rf "$OUT/chrome-extension"
cp -r "$ROOT/chrome-extension" "$OUT/chrome-extension"
cp -f "$ROOT/README.md" "$OUT/README.md"
cp -f "$ROOT/NOTICE.md" "$OUT/NOTICE.md"

echo "==> All builds & packages ready!"
ls -lh "$OUT/release"
