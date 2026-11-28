#!/usr/bin/env bash
set -euo pipefail

version="${1:-$(git describe --tags --abbrev=0 2>/dev/null | sed 's/^v//')}"
checksums="${2:-dist/checksums.txt}"

if [ -z "$version" ]; then
  echo "usage: $0 <version> [checksums.txt]" >&2
  exit 1
fi

if [ ! -f "$checksums" ]; then
  echo "missing $checksums, run goreleaser release first" >&2
  exit 1
fi

hash_for() {
  awk -v suffix="$1" 'index($2, suffix) == length($2) - length(suffix) + 1 { print $1 }' "$checksums"
}

windows_amd64="$(hash_for windows_amd64.zip)"
windows_arm64="$(hash_for windows_arm64.zip)"
darwin_amd64="$(hash_for darwin_amd64.tar.gz)"
darwin_arm64="$(hash_for darwin_arm64.tar.gz)"
linux_amd64="$(hash_for linux_amd64.tar.gz)"
linux_arm64="$(hash_for linux_arm64.tar.gz)"

for value in "$windows_amd64" "$windows_arm64" "$darwin_amd64" "$darwin_arm64" "$linux_amd64" "$linux_arm64"; do
  if [ -z "$value" ]; then
    echo "checksums are incomplete for version $version" >&2
    exit 1
  fi
done

base="https://github.com/PedroNascimento09/HandDrop/releases/download/v${version}"

mkdir -p packaging/homebrew/Formula
mkdir -p "packaging/winget/manifests/f/FotoShare/FotoShare/${version}"
mkdir -p packaging/flatpak

cat > packaging/homebrew/Formula/fotoshare.rb <<EOF
class Fotoshare < Formula
  desc "Share photos between your PC and phone over Wi-Fi"
  homepage "https://github.com/PedroNascimento09/HandDrop"
  version "${version}"
  license "MIT"

  on_macos do
    if Hardware::CPU.arm?
      url "${base}/fotoshare_${version}_darwin_arm64.tar.gz"
      sha256 "${darwin_arm64}"
    else
      url "${base}/fotoshare_${version}_darwin_amd64.tar.gz"
      sha256 "${darwin_amd64}"
    end
  end

  on_linux do
    if Hardware::CPU.arm?
      url "${base}/fotoshare_${version}_linux_arm64.tar.gz"
      sha256 "${linux_arm64}"
    else
      url "${base}/fotoshare_${version}_linux_amd64.tar.gz"
      sha256 "${linux_amd64}"
    end
  end

  def install
    bin.install "fotoshare"
  end

  test do
    system bin/"fotoshare", "discover", "-timeout", "300ms"
  end
end
EOF

cat > "packaging/winget/manifests/f/FotoShare/FotoShare/${version}/FotoShare.FotoShare.yaml" <<EOF
PackageIdentifier: FotoShare.FotoShare
PackageVersion: ${version}
DefaultLocale: en-US
ManifestType: version
ManifestVersion: 1.6.0
EOF

cat > "packaging/winget/manifests/f/FotoShare/FotoShare/${version}/FotoShare.FotoShare.installer.yaml" <<EOF
PackageIdentifier: FotoShare.FotoShare
PackageVersion: ${version}
Platform:
  - Windows.Desktop
MinimumOSVersion: 10.0.0.0
InstallerType: zip
NestedInstallerType: portable
NestedInstallerFiles:
  - RelativeFilePath: fotoshare.exe
    PortableCommandAlias: fotoshare
ReleaseDate: 2026-11-28
Installers:
  - Architecture: x64
    InstallerUrl: ${base}/fotoshare_${version}_windows_amd64.zip
    InstallerSha256: ${windows_amd64}
  - Architecture: arm64
    InstallerUrl: ${base}/fotoshare_${version}_windows_arm64.zip
    InstallerSha256: ${windows_arm64}
ManifestType: installer
ManifestVersion: 1.6.0
EOF

cat > "packaging/winget/manifests/f/FotoShare/FotoShare/${version}/FotoShare.FotoShare.locale.en-US.yaml" <<EOF
PackageIdentifier: FotoShare.FotoShare
PackageVersion: ${version}
PackageLocale: en-US
Publisher: FotoShare
PublisherUrl: https://github.com/PedroNascimento09/HandDrop
PublisherSupportUrl: https://github.com/PedroNascimento09/HandDrop/issues
PackageName: FotoShare
PackageUrl: https://github.com/PedroNascimento09/HandDrop
License: MIT
LicenseUrl: https://github.com/PedroNascimento09/HandDrop/blob/main/LICENSE
ShortDescription: Share photos between your PC and phone over Wi-Fi.
Description: FotoShare runs a tiny local server, shows a QR code and sends photos straight to the phone gallery. No accounts, no cloud, no app to install on the phone.
Moniker: fotoshare
Tags:
  - photo
  - share
  - qr
  - wifi
  - privacy
  - file-transfer
ManifestType: locale
ManifestVersion: 1.6.0
EOF

cat > packaging/flatpak/org.fotoshare.FotoShare.yml <<EOF
app-id: org.fotoshare.FotoShare
runtime: org.freedesktop.Platform
runtime-version: "24.08"
sdk: org.freedesktop.Sdk
command: fotoshare
finish-args:
  - --share=network
  - --filesystem=xdg-download
modules:
  - name: fotoshare
    buildsystem: simple
    build-commands:
      - install -Dm755 fotoshare /app/bin/fotoshare
      - install -Dm644 org.fotoshare.FotoShare.metainfo.xml /app/share/metainfo/org.fotoshare.FotoShare.metainfo.xml
      - install -Dm644 org.fotoshare.FotoShare.desktop /app/share/applications/org.fotoshare.FotoShare.desktop
      - install -Dm644 org.fotoshare.FotoShare.svg /app/share/icons/hicolor/scalable/apps/org.fotoshare.FotoShare.svg
    sources:
      - type: archive
        only-arches:
          - x86_64
        url: ${base}/fotoshare_${version}_linux_amd64.tar.gz
        sha256: ${linux_amd64}
      - type: archive
        only-arches:
          - aarch64
        url: ${base}/fotoshare_${version}_linux_arm64.tar.gz
        sha256: ${linux_arm64}
      - type: file
        path: org.fotoshare.FotoShare.metainfo.xml
      - type: file
        path: org.fotoshare.FotoShare.desktop
      - type: file
        path: org.fotoshare.FotoShare.svg
EOF

echo "packaging updated for ${version}"
