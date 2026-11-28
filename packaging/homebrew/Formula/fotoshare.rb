class Fotoshare < Formula
  desc "Share photos between your PC and phone over Wi-Fi"
  homepage "https://github.com/PedroNascimento09/HandDrop"
  version "0.1.0"
  license "MIT"

  on_macos do
    if Hardware::CPU.arm?
      url "https://github.com/PedroNascimento09/HandDrop/releases/download/v0.1.0/fotoshare_0.1.0_darwin_arm64.tar.gz"
      sha256 "33c28a96108c3d54e5c3a6c4e7f4f4d778e0e104650cd52fea94bd200573e749"
    else
      url "https://github.com/PedroNascimento09/HandDrop/releases/download/v0.1.0/fotoshare_0.1.0_darwin_amd64.tar.gz"
      sha256 "e7c1e517dbb787e86dca4615a6a0659cb04f2c25d02ded827833306d66c2b339"
    end
  end

  on_linux do
    if Hardware::CPU.arm?
      url "https://github.com/PedroNascimento09/HandDrop/releases/download/v0.1.0/fotoshare_0.1.0_linux_arm64.tar.gz"
      sha256 "cf7f041f7f5088419e471b3e81b591cfae5d54e2df1b31adeb1fca2859d4be9f"
    else
      url "https://github.com/PedroNascimento09/HandDrop/releases/download/v0.1.0/fotoshare_0.1.0_linux_amd64.tar.gz"
      sha256 "ea9a757e899fe81bab84aa76017f2a61f15bf2c69d5cf61b06cf57498a93575f"
    end
  end

  def install
    bin.install "fotoshare"
  end

  test do
    system bin/"fotoshare", "discover", "-timeout", "300ms"
  end
end
