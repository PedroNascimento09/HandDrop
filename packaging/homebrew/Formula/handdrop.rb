class Handdrop < Formula
  desc "Share photos between your PC and phone over Wi-Fi"
  homepage "https://github.com/PedroNascimento09/HandDrop"
  version "1.3.0"
  license "MIT"

  on_macos do
    if Hardware::CPU.arm?
      url "https://github.com/PedroNascimento09/HandDrop/releases/download/v1.3.0/handdrop_1.3.0_darwin_arm64.tar.gz"
      sha256 "9f2f510d3b66bd2c82468b41d57983862ab5694183828044e6e4f3456b0ace0d"
    else
      url "https://github.com/PedroNascimento09/HandDrop/releases/download/v1.3.0/handdrop_1.3.0_darwin_amd64.tar.gz"
      sha256 "daa663d820d1629b1ca687ee0e2afa1dfeddc50b9a3cd6afd5946a8883104372"
    end
  end

  on_linux do
    if Hardware::CPU.arm?
      url "https://github.com/PedroNascimento09/HandDrop/releases/download/v1.3.0/handdrop_1.3.0_linux_arm64.tar.gz"
      sha256 "279009e9c71ba2aaa32c1426550293ba3678c5d9715097375490537952cfe4e7"
    else
      url "https://github.com/PedroNascimento09/HandDrop/releases/download/v1.3.0/handdrop_1.3.0_linux_amd64.tar.gz"
      sha256 "0b7ac8ac155132b173851455c879c79789eb10af4b45f00db466288517fdc23d"
    end
  end

  def install
    bin.install "handdrop"
  end

  test do
    system bin/"handdrop", "discover", "-timeout", "300ms"
  end
end
