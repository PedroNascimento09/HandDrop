class Handdrop < Formula
  desc "Share files between your PC and phone over Wi-Fi"
  homepage "https://github.com/PedroNascimento09/HandDrop"
  version "0.1.5"
  license "MIT"

  on_macos do
    if Hardware::CPU.arm?
      url "https://github.com/PedroNascimento09/HandDrop/releases/download/v0.1.5/handdrop_0.1.5_darwin_arm64.tar.gz"
      sha256 "749ac8e83f9f9bdb2131f0324ac85b47cfe80dfedf16b86cfda5e910db0e6f2b"
    else
      url "https://github.com/PedroNascimento09/HandDrop/releases/download/v0.1.5/handdrop_0.1.5_darwin_amd64.tar.gz"
      sha256 "1a789beb458c80ccd1106ec93a6cc0956fa19c4e7f2340ef7ef77263ad972c91"
    end
  end

  on_linux do
    if Hardware::CPU.arm?
      url "https://github.com/PedroNascimento09/HandDrop/releases/download/v0.1.5/handdrop_0.1.5_linux_arm64.tar.gz"
      sha256 "134d7563aee0ca41fa843a40e81ff8eab06e2da125cf371ae5b4157d07524382"
    else
      url "https://github.com/PedroNascimento09/HandDrop/releases/download/v0.1.5/handdrop_0.1.5_linux_amd64.tar.gz"
      sha256 "6004d0ddbf93845f0d14639b4c12bdb96d2d708558db80baa4ea02f09ba13b3c"
    end
  end

  def install
    bin.install "handdrop"
  end

  test do
    system bin/"handdrop", "discover", "-timeout", "300ms"
  end
end
