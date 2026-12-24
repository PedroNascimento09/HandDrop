class Handdrop < Formula
  desc "Share files between your PC and phone over Wi-Fi"
  homepage "https://github.com/PedroNascimento09/HandDrop"
  version "0.1.6"
  license "MIT"

  on_macos do
    if Hardware::CPU.arm?
      url "https://github.com/PedroNascimento09/HandDrop/releases/download/v0.1.6/handdrop_0.1.6_darwin_arm64.tar.gz"
      sha256 "d82ea811eca90a913e4f569e7e11ef75bc57f1ad065e9155dd83edccbbd35aca"
    else
      url "https://github.com/PedroNascimento09/HandDrop/releases/download/v0.1.6/handdrop_0.1.6_darwin_amd64.tar.gz"
      sha256 "f51067a375b2f15036d0adcf211946edda074df41d3a6cc929e33fedc4a29d4a"
    end
  end

  on_linux do
    if Hardware::CPU.arm?
      url "https://github.com/PedroNascimento09/HandDrop/releases/download/v0.1.6/handdrop_0.1.6_linux_arm64.tar.gz"
      sha256 "4cb348a9313fb5065b911a1aaed1519cc532250173c9b3ad01857120c1651f14"
    else
      url "https://github.com/PedroNascimento09/HandDrop/releases/download/v0.1.6/handdrop_0.1.6_linux_amd64.tar.gz"
      sha256 "fca8c51ef5cc9ff779771168128e32402a8b90db531e498b7dec6a164b63b268"
    end
  end

  def install
    bin.install "handdrop"
  end

  test do
    system bin/"handdrop", "discover", "-timeout", "300ms"
  end
end
