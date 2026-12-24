class Handdrop < Formula
  desc "Share files between your PC and phone over Wi-Fi"
  homepage "https://github.com/PedroNascimento09/HandDrop"
  version "0.1.6"
  license "MIT"

  on_macos do
    if Hardware::CPU.arm?
      url "https://github.com/PedroNascimento09/HandDrop/releases/download/v0.1.6/handdrop_0.1.6_darwin_arm64.tar.gz"
      sha256 "4d2f84c4b816fcb0be49cb995572d386276e14b453a58c4ba095379a56576aa3"
    else
      url "https://github.com/PedroNascimento09/HandDrop/releases/download/v0.1.6/handdrop_0.1.6_darwin_amd64.tar.gz"
      sha256 "427d3e7969a88ea5aee05215b59d1e77db51118e342576e62d70ee29eed8e9af"
    end
  end

  on_linux do
    if Hardware::CPU.arm?
      url "https://github.com/PedroNascimento09/HandDrop/releases/download/v0.1.6/handdrop_0.1.6_linux_arm64.tar.gz"
      sha256 "0ea3e23d8a60702711195a399fe393d17ad377afab63266a7d4cd367388dc5a4"
    else
      url "https://github.com/PedroNascimento09/HandDrop/releases/download/v0.1.6/handdrop_0.1.6_linux_amd64.tar.gz"
      sha256 "b74df17a3ebcd77f9c263dfeefbc1c4d8d5458942885fc76b739214a2d9f6990"
    end
  end

  def install
    bin.install "handdrop"
  end

  test do
    system bin/"handdrop", "discover", "-timeout", "300ms"
  end
end
