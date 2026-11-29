class Handdrop < Formula
  desc "Share photos between your PC and phone over Wi-Fi"
  homepage "https://github.com/PedroNascimento09/HandDrop"
  version "0.1.1"
  license "MIT"

  on_macos do
    if Hardware::CPU.arm?
      url "https://github.com/PedroNascimento09/HandDrop/releases/download/v0.1.1/handdrop_0.1.1_darwin_arm64.tar.gz"
      sha256 "4a582263c1508b9141c4a82f92c0c8d173639285311cc1b791dd3fa1fc70052a"
    else
      url "https://github.com/PedroNascimento09/HandDrop/releases/download/v0.1.1/handdrop_0.1.1_darwin_amd64.tar.gz"
      sha256 "0ed0552e77b2e74f60bf3b0d88e4d335edb303ba9ef522e83267a1ba4b184200"
    end
  end

  on_linux do
    if Hardware::CPU.arm?
      url "https://github.com/PedroNascimento09/HandDrop/releases/download/v0.1.1/handdrop_0.1.1_linux_arm64.tar.gz"
      sha256 "0e15a167da17a0131ef147c03b1db9afd785ea97891e16f542354ffe81de58b1"
    else
      url "https://github.com/PedroNascimento09/HandDrop/releases/download/v0.1.1/handdrop_0.1.1_linux_amd64.tar.gz"
      sha256 "a0b6d67942346ee5a08c9ed789663319edfff5977df7c48a544f0e82ce604438"
    end
  end

  def install
    bin.install "handdrop"
  end

  test do
    system bin/"handdrop", "discover", "-timeout", "300ms"
  end
end
