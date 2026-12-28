#!/usr/bin/env bash
set -euo pipefail

version="${1:?usage: package-gui-release.sh <version> [output-dir]}"
output_dir="${2:-dist}"
version="${version#v}"
if [[ ! "$version" =~ ^[0-9A-Za-z._+-]+$ ]]; then
  echo "invalid release version: $version" >&2
  exit 1
fi

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$repo_root"
mkdir -p "$output_dir"
output_dir="$(cd "$output_dir" && pwd)"

stage="$(mktemp -d "${TMPDIR:-/tmp}/clash-speedtest-gui.XXXXXX")"
trap 'rm -rf "$stage"' EXIT

commit="${GITHUB_SHA:-}"
if [[ -z "$commit" ]]; then
  commit="$(git rev-parse --short HEAD 2>/dev/null || true)"
fi
commit="${commit:-unknown}"

goos="$(go env GOOS)"
goarch="$(go env GOARCH)"
cli_ldflags="-s -w -X main.version=$version -X main.commit=$commit"
gui_ldflags="-s -w"

build_darwin_binaries() {
  local arch="$1"
  local clang_arch="$2"
  CGO_ENABLED=0 GOOS=darwin GOARCH="$arch" go build -trimpath -tags=with_gvisor \
    -ldflags "$cli_ldflags" -o "$stage/cli-$arch" .
  GOOS=darwin GOARCH="$arch" CGO_ENABLED=1 \
    CC="clang -arch $clang_arch" CXX="clang++ -arch $clang_arch" \
    go build -trimpath -ldflags "$gui_ldflags" -o "$stage/gui-$arch" ./gui
}

if [[ "$goos" == "darwin" ]]; then
  # Fyne needs cgo, so build one slice per architecture on macOS and combine
  # the matching CLI and GUI slices into universal release binaries.
  build_darwin_binaries amd64 x86_64
  build_darwin_binaries arm64 arm64
  lipo -create "$stage/cli-amd64" "$stage/cli-arm64" -output "$stage/clash-speedtest"
  lipo -create "$stage/gui-amd64" "$stage/gui-arm64" -output "$stage/clash-speedtest-gui"

  bundle_name="Clash SpeedTest.app"
  bundle="$output_dir/$bundle_name"
  if [[ -e "$bundle" ]]; then
    rm -rf "$bundle"
  fi
  mkdir -p "$bundle/Contents/MacOS"
  cp "$stage/clash-speedtest" "$bundle/Contents/MacOS/clash-speedtest"
  cp "$stage/clash-speedtest-gui" "$bundle/Contents/MacOS/clash-speedtest-gui"
  cat > "$bundle/Contents/Info.plist" <<EOF
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>CFBundleDevelopmentRegion</key><string>zh_CN</string>
  <key>CFBundleDisplayName</key><string>Clash SpeedTest</string>
  <key>CFBundleExecutable</key><string>clash-speedtest-gui</string>
  <key>CFBundleIdentifier</key><string>io.github.faceair.clash-speedtest.gui</string>
  <key>CFBundleInfoDictionaryVersion</key><string>6.0</string>
  <key>CFBundleName</key><string>Clash SpeedTest</string>
  <key>CFBundlePackageType</key><string>APPL</string>
  <key>CFBundleShortVersionString</key><string>$version</string>
  <key>CFBundleVersion</key><string>1</string>
  <key>LSApplicationCategoryType</key><string>public.app-category.utilities</string>
  <key>NSHighResolutionCapable</key><true/>
</dict>
</plist>
EOF

  if command -v codesign >/dev/null 2>&1; then
    codesign --force --deep --sign - "$bundle"
    codesign --verify --deep --strict "$bundle"
  fi
  asset="clash-speedtest-gui_${version}_darwin_universal.tar.gz"
  tar -czf "$output_dir/$asset" -C "$output_dir" "$bundle_name"
else
  suffix=""
  if [[ "$goos" == "windows" ]]; then
    suffix=".exe"
  fi
  CGO_ENABLED=0 go build -trimpath -tags=with_gvisor \
    -ldflags "$cli_ldflags" -o "$stage/clash-speedtest$suffix" .
  CGO_ENABLED=1 go build -trimpath -ldflags "$gui_ldflags" \
    -o "$stage/clash-speedtest-gui$suffix" ./gui

  asset="clash-speedtest-gui_${version}_${goos}_${goarch}.tar.gz"
  tar -czf "$output_dir/$asset" -C "$stage" "clash-speedtest$suffix" "clash-speedtest-gui$suffix"
fi

echo "Packaged $output_dir/$asset"
