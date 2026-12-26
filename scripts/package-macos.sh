#!/bin/bash
# Build the local-only edition without loading Apple signing credentials.
set -euo pipefail
cd "$(dirname "$0")/.."
root="$PWD"
derived="${DERIVED_DATA_PATH:-$root/build/DerivedData-local}"
out="$root/build/macos"
# Retain the existing sandbox so upgrades keep their local history and preferences.
bundle=io.github.skysliences.MacCopy.local
version="${1:-}"
settings=(SWIFT_ACTIVE_COMPILATION_CONDITIONS=MACCOPY_LOCAL)
if [[ -n "$version" ]]; then
  if [[ ! "$version" =~ ^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$ ]]; then
    echo "Expected an X.Y.Z version" >&2
    exit 1
  fi
  settings+=("MARKETING_VERSION=$version")
fi
if [[ -n "${GITHUB_RUN_NUMBER:-}" ]]; then
  settings+=("CURRENT_PROJECT_VERSION=$GITHUB_RUN_NUMBER")
fi

xcodebuild -quiet -project Maccy.xcodeproj -scheme Maccy -configuration Release \
  -destination 'generic/platform=macOS' -derivedDataPath "$derived" \
  -onlyUsePackageVersionsFromResolvedFile \
  'ARCHS=arm64 x86_64' ONLY_ACTIVE_ARCH=NO CODE_SIGNING_ALLOWED=NO \
  CODE_SIGN_ENTITLEMENTS= DEVELOPMENT_TEAM= MACCY_BUNDLE_ID="$bundle" \
  "${settings[@]}" build

work=$(mktemp -d "${TMPDIR:-/tmp}/MochiClip-package.XXXXXXXX")
trap 'rm -rf -- "$work"' EXIT
mkdir -p "$work/image" "$out"
app="$work/image/MochiClip.app"
ditto "$derived/Build/Products/Release/MochiClip.app" "$app"
info="$app/Contents/Info.plist"
actual=$(plutil -extract CFBundleShortVersionString raw "$info")
[[ "$actual" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ && "$actual" = "${version:-$actual}" ]]
[[ "$(plutil -extract CFBundleIdentifier raw "$info")" = "$bundle" ]]
[[ "$(plutil -extract CFBundleExecutable raw "$info")" = MochiClip ]]
[[ "$(plutil -extract CFBundleDisplayName raw "$info")" = MochiClip ]]
for locale in en zh-Hans zh-Hant; do
  case "$locale" in
    en) brand=MochiClip ;;
    zh-Hans) brand=麻薯剪贴板 ;;
    zh-Hant) brand=麻薯剪貼板 ;;
  esac
  localization="$app/Contents/Resources/$locale.lproj/InfoPlist.strings"
  [[ "$(plutil -extract CFBundleDisplayName raw "$localization")" = "$brand" ]]
  [[ "$(plutil -extract CFBundleName raw "$localization")" = "$brand" ]]
done
[[ ! -e "$app/Contents/embedded.provisionprofile" ]]
for file in Assets.car AppIcon.icns PrivacyInfo.xcprivacy LICENSE ThirdPartyNotices.txt \
            en.lproj/PrivacyPolicy.html zh-Hans.lproj/PrivacyPolicy.html; do
  if [[ ! -s "$app/Contents/Resources/$file" ]]; then
    echo "Missing application resource: $file" >&2
    exit 1
  fi
done

codesign --force --sign - --options runtime --entitlements scripts/MochiClip.local.entitlements "$app"
codesign --verify --deep --strict --all-architectures "$app"
for arch in arm64 x86_64; do
  lipo "$app/Contents/MacOS/MochiClip" -verify_arch "$arch"
  codesign --display --arch "$arch" --entitlements - --xml "$app" > "$work/grants.plist"
  python3 - "$work/grants.plist" scripts/MochiClip.local.entitlements <<'PY'
import plistlib
import sys
from pathlib import Path
actual, expected = (plistlib.loads(Path(p).read_bytes()) for p in sys.argv[1:])
if actual != expected:
    sys.exit("Unexpected entitlements in the local macOS build")
PY
done

base=MochiClip-macOS-Universal
ditto -c -k --keepParent --sequesterRsrc "$app" "$work/$base.zip"
ditto -x -k "$work/$base.zip" "$work/unpacked"
codesign --verify --deep --strict --all-architectures "$work/unpacked/MochiClip.app"
ln -s /Applications "$work/image/Applications"
hdiutil create -quiet -volname "MochiClip $actual" -srcfolder "$work/image" \
  -format UDZO -fs HFS+ "$work/$base.dmg"
hdiutil verify -quiet "$work/$base.dmg"
mv "$work/$base.zip" "$work/$base.dmg" "$out/"
cd "$out"
shasum -a 256 "$base.zip" "$base.dmg" > SHA256SUMS.txt
shasum -a 256 -c SHA256SUMS.txt
echo "MochiClip $actual (arm64 + x86_64) in $out"
if [[ -n "${GITHUB_OUTPUT:-}" ]]; then
  echo "version=$actual" >> "$GITHUB_OUTPUT"
fi
