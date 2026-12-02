class Handdrop < Formula
  desc "Share files between your PC and phone over Wi-Fi"
  homepage "https://github.com/PedroNascimento09/HandDrop"
  version "0.1.4"
  license "MIT"

  on_macos do
    if Hardware::CPU.arm?
      url "https://github.com/PedroNascimento09/HandDrop/releases/download/v0.1.4/handdrop_0.1.4_darwin_arm64.tar.gz"
      sha256 "479e0c2e83e7f1e712a82b4b7e5f50bc998196ec5623fe88c5f6baca6d53d97e"
    else
      url "https://github.com/PedroNascimento09/HandDrop/releases/download/v0.1.4/handdrop_0.1.4_darwin_amd64.tar.gz"
      sha256 "66355e08dc398f12bf0037eb77ae82a402634514f52c15339165bf0da68fe4ba"
    end
  end

  on_linux do
    if Hardware::CPU.arm?
      url "https://github.com/PedroNascimento09/HandDrop/releases/download/v0.1.4/handdrop_0.1.4_linux_arm64.tar.gz"
      sha256 "30ac5c2bea2e365ba58b71050f5071d6a5c0a059c18692f7a1331cb81985418c"
    else
      url "https://github.com/PedroNascimento09/HandDrop/releases/download/v0.1.4/handdrop_0.1.4_linux_amd64.tar.gz"
      sha256 "c80854c7988bfa304c5626693f8ec3f6d53a70612e9e35b5ede4af4819497ef4"
    end
  end

  def install
    bin.install "handdrop"
  end

  test do
    system bin/"handdrop", "discover", "-timeout", "300ms"
  end
end
