class Handdrop < Formula
  desc "Share photos between your PC and phone over Wi-Fi"
  homepage "https://github.com/PedroNascimento09/HandDrop"
  version "0.1.0"
  license "MIT"

  on_macos do
    if Hardware::CPU.arm?
      url "https://github.com/PedroNascimento09/HandDrop/releases/download/v0.1.0/handdrop_0.1.0_darwin_arm64.tar.gz"
      sha256 "bfd5b790752cda96c1419b999c7c38610145e2ce8ec68b0636eaaa8d070d4338"
    else
      url "https://github.com/PedroNascimento09/HandDrop/releases/download/v0.1.0/handdrop_0.1.0_darwin_amd64.tar.gz"
      sha256 "befcd198b1529745226e0e83ddaebc0ae180544076262cfdc27916e818c71389"
    end
  end

  on_linux do
    if Hardware::CPU.arm?
      url "https://github.com/PedroNascimento09/HandDrop/releases/download/v0.1.0/handdrop_0.1.0_linux_arm64.tar.gz"
      sha256 "b831f1214c31426e13dc9d4e91bf11d313cd3b63928eae0effd3a0555068ce69"
    else
      url "https://github.com/PedroNascimento09/HandDrop/releases/download/v0.1.0/handdrop_0.1.0_linux_amd64.tar.gz"
      sha256 "68a4d20ab51e6fb45edb56e4d58343598f6572418b3c8dab19e973fee11f6d0b"
    end
  end

  def install
    bin.install "handdrop"
  end

  test do
    system bin/"handdrop", "discover", "-timeout", "300ms"
  end
end
