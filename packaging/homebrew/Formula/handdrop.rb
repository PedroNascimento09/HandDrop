class Handdrop < Formula
  desc "Share photos between your PC and phone over Wi-Fi"
  homepage "https://github.com/PedroNascimento09/HandDrop"
  version "0.1.0"
  license "MIT"

  on_macos do
    if Hardware::CPU.arm?
      url "https://github.com/PedroNascimento09/HandDrop/releases/download/v0.1.0/handdrop_0.1.0_darwin_arm64.tar.gz"
      sha256 "dc1f82fecc3738bc8423d2782890df6d02d9b7a61e9589e1e198bba7cff9a88c"
    else
      url "https://github.com/PedroNascimento09/HandDrop/releases/download/v0.1.0/handdrop_0.1.0_darwin_amd64.tar.gz"
      sha256 "d570db7174533c43e522b9f6e6a072390a23af9bdb8900408655f0e859ccd18f"
    end
  end

  on_linux do
    if Hardware::CPU.arm?
      url "https://github.com/PedroNascimento09/HandDrop/releases/download/v0.1.0/handdrop_0.1.0_linux_arm64.tar.gz"
      sha256 "4300762e46c7d73f3df8497042f90bcdbae66aad97c6d774c69b10c9d94337f1"
    else
      url "https://github.com/PedroNascimento09/HandDrop/releases/download/v0.1.0/handdrop_0.1.0_linux_amd64.tar.gz"
      sha256 "0016450e5925d53c242d7e5c8c7f7482261187c67c58fb25368a5eca1039afb6"
    end
  end

  def install
    bin.install "handdrop"
  end

  test do
    system bin/"handdrop", "discover", "-timeout", "300ms"
  end
end
