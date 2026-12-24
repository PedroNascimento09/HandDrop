class Handdrop < Formula
  desc "Share files between your PC and phone over Wi-Fi"
  homepage "https://github.com/PedroNascimento09/HandDrop"
  version "0.1.6"
  license "MIT"

  on_macos do
    if Hardware::CPU.arm?
      url "https://github.com/PedroNascimento09/HandDrop/releases/download/v0.1.6/handdrop_0.1.6_darwin_arm64.tar.gz"
      sha256 "99fbb2d67f6b478545c94c3a111a8eb15fd21e15535a624a7c9e49261a728ed9"
    else
      url "https://github.com/PedroNascimento09/HandDrop/releases/download/v0.1.6/handdrop_0.1.6_darwin_amd64.tar.gz"
      sha256 "eecb768fce18c09c52e0aee4c981cc0cd25f8ebf93d6c44f4d2a5f322805f9d0"
    end
  end

  on_linux do
    if Hardware::CPU.arm?
      url "https://github.com/PedroNascimento09/HandDrop/releases/download/v0.1.6/handdrop_0.1.6_linux_arm64.tar.gz"
      sha256 "96fc43d7b39e9ae4f034f05f3de74970310899386e914fec4d2cf22dba11a835"
    else
      url "https://github.com/PedroNascimento09/HandDrop/releases/download/v0.1.6/handdrop_0.1.6_linux_amd64.tar.gz"
      sha256 "ebc391af7817fbf755581ee9c4bc2cba3feaea1d0f558f795b5872b7ba58011e"
    end
  end

  def install
    bin.install "handdrop"
  end

  test do
    system bin/"handdrop", "discover", "-timeout", "300ms"
  end
end
