class Handdrop < Formula
  desc "Share photos between your PC and phone over Wi-Fi"
  homepage "https://github.com/PedroNascimento09/HandDrop"
  version "1.3.2"
  license "MIT"

  on_macos do
    if Hardware::CPU.arm?
      url "https://github.com/PedroNascimento09/HandDrop/releases/download/v1.3.2/handdrop_1.3.2_darwin_arm64.tar.gz"
      sha256 "6627a7a44892db4905e6fa5d4acc84a6f2c1ebc03c09497304af6719c1ba5d8c"
    else
      url "https://github.com/PedroNascimento09/HandDrop/releases/download/v1.3.2/handdrop_1.3.2_darwin_amd64.tar.gz"
      sha256 "964268bbe57a083205dca9264a38d72c8d72ffc414d3c89278d1d29ca7735fa5"
    end
  end

  on_linux do
    if Hardware::CPU.arm?
      url "https://github.com/PedroNascimento09/HandDrop/releases/download/v1.3.2/handdrop_1.3.2_linux_arm64.tar.gz"
      sha256 "f935fef37c8b7a523d026b8fab39185bfd1e596ddfba5b5887321f0d322ec212"
    else
      url "https://github.com/PedroNascimento09/HandDrop/releases/download/v1.3.2/handdrop_1.3.2_linux_amd64.tar.gz"
      sha256 "b51064692ba7afbd0e95fdd680d1efaf259063868bf7d5eda86555c0d4046c8b"
    end
  end

  def install
    bin.install "handdrop"
  end

  test do
    system bin/"handdrop", "discover", "-timeout", "300ms"
  end
end
