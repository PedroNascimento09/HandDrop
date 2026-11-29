class Handdrop < Formula
  desc "Share photos between your PC and phone over Wi-Fi"
  homepage "https://github.com/PedroNascimento09/HandDrop"
  version "0.1.2"
  license "MIT"

  on_macos do
    if Hardware::CPU.arm?
      url "https://github.com/PedroNascimento09/HandDrop/releases/download/v0.1.2/handdrop_0.1.2_darwin_arm64.tar.gz"
      sha256 "0000000000000000000000000000000000000000000000000000000000000004"
    else
      url "https://github.com/PedroNascimento09/HandDrop/releases/download/v0.1.2/handdrop_0.1.2_darwin_amd64.tar.gz"
      sha256 "0000000000000000000000000000000000000000000000000000000000000003"
    end
  end

  on_linux do
    if Hardware::CPU.arm?
      url "https://github.com/PedroNascimento09/HandDrop/releases/download/v0.1.2/handdrop_0.1.2_linux_arm64.tar.gz"
      sha256 "0000000000000000000000000000000000000000000000000000000000000006"
    else
      url "https://github.com/PedroNascimento09/HandDrop/releases/download/v0.1.2/handdrop_0.1.2_linux_amd64.tar.gz"
      sha256 "0000000000000000000000000000000000000000000000000000000000000005"
    end
  end

  def install
    bin.install "handdrop"
  end

  test do
    system bin/"handdrop", "discover", "-timeout", "300ms"
  end
end
