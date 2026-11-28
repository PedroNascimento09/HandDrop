class Handdrop < Formula
  desc "Share photos between your PC and phone over Wi-Fi"
  homepage "https://github.com/PedroNascimento09/HandDrop"
  version "0.1.0"
  license "MIT"

  on_macos do
    if Hardware::CPU.arm?
      url "https://github.com/PedroNascimento09/HandDrop/releases/download/v0.1.0/handdrop_0.1.0_darwin_arm64.tar.gz"
      sha256 "3d0655aae99b6b43067b265cfe513822dfc028cfaa0615f51f957296925349f6"
    else
      url "https://github.com/PedroNascimento09/HandDrop/releases/download/v0.1.0/handdrop_0.1.0_darwin_amd64.tar.gz"
      sha256 "02e95af1159c2f03f0bf39f5e53d943aff88a84e8ba108c955b38b710b4d5656"
    end
  end

  on_linux do
    if Hardware::CPU.arm?
      url "https://github.com/PedroNascimento09/HandDrop/releases/download/v0.1.0/handdrop_0.1.0_linux_arm64.tar.gz"
      sha256 "1db376ac4c415fc698d7c503661ae347c0b63f7e661f46043500ed2deec91992"
    else
      url "https://github.com/PedroNascimento09/HandDrop/releases/download/v0.1.0/handdrop_0.1.0_linux_amd64.tar.gz"
      sha256 "e869fcee15e07182b1eeb3cba61da5c1c3674709f6d2021361ffdc539eb552d0"
    end
  end

  def install
    bin.install "handdrop"
  end

  test do
    system bin/"handdrop", "discover", "-timeout", "300ms"
  end
end
