#!/usr/bin/env bash
set -euo pipefail

version="${1:-$(git describe --tags --abbrev=0 2>/dev/null | sed 's/^v//')}"
release_date="${RELEASE_DATE:-$(date +%F)}"
checksums="${2:-dist/checksums.txt}"

if [ -z "$version" ]; then
  echo "usage: $0 <version> [checksums.txt]" >&2
  exit 1
fi

if [ ! -f "$checksums" ]; then
  echo "missing $checksums, run goreleaser release first" >&2
  exit 1
fi

# hash_for finds the checksum of one artifact by its file name. The prefix is
# not optional decoration: the installer checksum list carries both the setup
# programs and the portable tray executables, and both end in
# _windows_amd64.exe, so a bare suffix match returned two hashes and wrote a
# second one on a line of its own.
hash_for() {
  awk -v suffix="$1" -v prefix="${2:-}" '{
    name = $2
    sub(/^\*/, "", name)
    sub(/^.*\//, "", name)
    if (index(name, suffix) != length(name) - length(suffix) + 1) next
    if (prefix != "" && index(name, prefix) != 1) next
    print $1
  }' "$checksums"
}

# New releases ship one universal Windows setup that installs x64 or ARM64.
# The checksum list also carries the stable handdrop-setup_windows.exe copy,
# so the universal hash must match the versioned name exactly.
# An older checksum file may still carry the per-architecture setup names, so
# the script falls back to them to keep old manifests reproducible.
exact_hash() {
  awk -v name="$1" '{
    n = $2
    sub(/^\*/, "", n)
    sub(/^.*\//, "", n)
    if (n == name) print $1
  }' "$checksums"
}
setup_universal="$(exact_hash "handdrop-setup_${version}_windows.exe")"
setup_amd64="$(hash_for _windows_amd64.exe handdrop-setup_)"
setup_arm64="$(hash_for _windows_arm64.exe handdrop-setup_)"
if [ -n "$setup_universal" ]; then
  setup_x64_url="handdrop-setup_${version}_windows.exe"
  setup_arm64_url="handdrop-setup_${version}_windows.exe"
  setup_x64_hash="$setup_universal"
  setup_arm64_hash="$setup_universal"
else
  setup_x64_url="handdrop-setup_${version}_windows_amd64.exe"
  setup_arm64_url="handdrop-setup_${version}_windows_arm64.exe"
  setup_x64_hash="$setup_amd64"
  setup_arm64_hash="$setup_arm64"
fi
darwin_amd64="$(hash_for darwin_amd64.tar.gz)"
darwin_arm64="$(hash_for darwin_arm64.tar.gz)"
linux_amd64="$(hash_for linux_amd64.tar.gz)"
linux_arm64="$(hash_for linux_arm64.tar.gz)"

for value in "$setup_x64_hash" "$setup_arm64_hash" "$darwin_amd64" "$darwin_arm64" "$linux_amd64" "$linux_arm64"; do
  if [ -z "$value" ]; then
    echo "checksums are incomplete for version $version" >&2
    exit 1
  fi
done

base="https://github.com/PedroNascimento09/HandDrop/releases/download/v${version}"

mkdir -p packaging/homebrew/Formula
mkdir -p "packaging/winget/manifests/h/HandDrop/HandDrop/${version}"
mkdir -p packaging/flatpak

cat > packaging/homebrew/Formula/handdrop.rb <<EOF
class Handdrop < Formula
  desc "Share files between your PC and phone over Wi-Fi"
  homepage "https://github.com/PedroNascimento09/HandDrop"
  version "${version}"
  license "MIT"

  on_macos do
    if Hardware::CPU.arm?
      url "${base}/handdrop_${version}_darwin_arm64.tar.gz"
      sha256 "${darwin_arm64}"
    else
      url "${base}/handdrop_${version}_darwin_amd64.tar.gz"
      sha256 "${darwin_amd64}"
    end
  end

  on_linux do
    if Hardware::CPU.arm?
      url "${base}/handdrop_${version}_linux_arm64.tar.gz"
      sha256 "${linux_arm64}"
    else
      url "${base}/handdrop_${version}_linux_amd64.tar.gz"
      sha256 "${linux_amd64}"
    end
  end

  def install
    bin.install "handdrop"
  end

  test do
    system bin/"handdrop", "discover", "-timeout", "300ms"
  end
end
EOF

cat > "packaging/winget/manifests/h/HandDrop/HandDrop/${version}/HandDrop.HandDrop.yaml" <<EOF
# yaml-language-server: \$schema=https://aka.ms/winget-manifest.version.1.10.0.schema.json
PackageIdentifier: HandDrop.HandDrop
PackageVersion: ${version}
DefaultLocale: en-US
ManifestType: version
ManifestVersion: 1.10.0
EOF

cat > "packaging/winget/manifests/h/HandDrop/HandDrop/${version}/HandDrop.HandDrop.installer.yaml" <<EOF
# yaml-language-server: \$schema=https://aka.ms/winget-manifest.installer.1.10.0.schema.json
PackageIdentifier: HandDrop.HandDrop
PackageVersion: ${version}
InstallerLocale: en-US
MinimumOSVersion: 10.0.0.0
Platform:
  - Windows.Desktop
InstallerType: inno
Scope: user
UpgradeBehavior: install
ReleaseDate: ${release_date}
Installers:
  - Architecture: x64
    InstallerUrl: ${base}/${setup_x64_url}
    InstallerSha256: ${setup_x64_hash}
    InstallerSwitches:
      Silent: /VERYSILENT /SUPPRESSMSGBOXES /NORESTART
      SilentWithProgress: /VERYSILENT /SUPPRESSMSGBOXES /NORESTART
  - Architecture: arm64
    InstallerUrl: ${base}/${setup_arm64_url}
    InstallerSha256: ${setup_arm64_hash}
    InstallerSwitches:
      Silent: /VERYSILENT /SUPPRESSMSGBOXES /NORESTART
      SilentWithProgress: /VERYSILENT /SUPPRESSMSGBOXES /NORESTART
ManifestType: installer
ManifestVersion: 1.10.0
EOF

cat > "packaging/winget/manifests/h/HandDrop/HandDrop/${version}/HandDrop.HandDrop.locale.en-US.yaml" <<EOF
# yaml-language-server: \$schema=https://aka.ms/winget-manifest.defaultLocale.1.10.0.schema.json
PackageIdentifier: HandDrop.HandDrop
PackageVersion: ${version}
PackageLocale: en-US
Publisher: HandDrop
PublisherUrl: https://github.com/PedroNascimento09/HandDrop
PublisherSupportUrl: https://github.com/PedroNascimento09/HandDrop/issues
PackageName: HandDrop
PackageUrl: https://github.com/PedroNascimento09/HandDrop
License: MIT
LicenseUrl: https://github.com/PedroNascimento09/HandDrop/blob/main/LICENSE
Copyright: Copyright (c) 2026 HandDrop contributors
ShortDescription: Share files between your PC and phone over Wi-Fi.
Description: "HandDrop runs a tiny local server, shows a QR code and sends any file straight to the phone: photos to the gallery, documents and archives to Files. It also sends files PC to PC (Beam) and, on Windows, creates a private Wi-Fi link when there is no shared router. No accounts, no cloud, no app to install on the phone."
Moniker: handdrop
Tags:
  - photo
  - file
  - document
  - share
  - qr
  - wifi
  - privacy
  - file-transfer
  - pc-to-pc
ManifestType: defaultLocale
ManifestVersion: 1.10.0
EOF

cat > packaging/flatpak/org.handdrop.HandDrop.yml <<EOF
app-id: org.handdrop.HandDrop
runtime: org.freedesktop.Platform
runtime-version: "24.08"
sdk: org.freedesktop.Sdk
command: handdrop
finish-args:
  - --share=network
  - --filesystem=xdg-download
modules:
  - name: handdrop
    buildsystem: simple
    build-commands:
      - install -Dm755 handdrop /app/bin/handdrop
      - install -Dm644 org.handdrop.HandDrop.metainfo.xml /app/share/metainfo/org.handdrop.HandDrop.metainfo.xml
      - install -Dm644 org.handdrop.HandDrop.desktop /app/share/applications/org.handdrop.HandDrop.desktop
      - install -Dm644 org.handdrop.HandDrop.svg /app/share/icons/hicolor/scalable/apps/org.handdrop.HandDrop.svg
    sources:
      - type: archive
        only-arches:
          - x86_64
        url: ${base}/handdrop_${version}_linux_amd64.tar.gz
        sha256: ${linux_amd64}
      - type: archive
        only-arches:
          - aarch64
        url: ${base}/handdrop_${version}_linux_arm64.tar.gz
        sha256: ${linux_arm64}
      - type: file
        path: org.handdrop.HandDrop.metainfo.xml
      - type: file
        path: org.handdrop.HandDrop.desktop
      - type: file
        path: org.handdrop.HandDrop.svg
EOF

echo "packaging updated for ${version}"
