class Handdrop < Formula
  desc "Share photos between your PC and phone over Wi-Fi"
  homepage "https://github.com/PedroNascimento09/HandDrop"
  version "1.3.3"
  license "MIT"

  on_macos do
    if Hardware::CPU.arm?
      url "https://github.com/PedroNascimento09/HandDrop/releases/download/v1.3.3/handdrop_1.3.3_darwin_arm64.tar.gz"
      sha256 "d93adf45c38d2bca7097552ffd43bc5a853bacee57b421baa5f3c5cadc327890"
    else
      url "https://github.com/PedroNascimento09/HandDrop/releases/download/v1.3.3/handdrop_1.3.3_darwin_amd64.tar.gz"
      sha256 "e6bb46cdc7db239ed6e8854924cb337b9b97ab05c61591c832ad935439706986"
    end
  end

  on_linux do
    if Hardware::CPU.arm?
      url "https://github.com/PedroNascimento09/HandDrop/releases/download/v1.3.3/handdrop_1.3.3_linux_arm64.tar.gz"
      sha256 "05d4eb15b0a930df982aea9259b7ecbe9bcf29a39ae1301d3033eb661667d46c"
    else
      url "https://github.com/PedroNascimento09/HandDrop/releases/download/v1.3.3/handdrop_1.3.3_linux_amd64.tar.gz"
      sha256 "fefd75d1015e6f0194627451bb41451c9d009dd5c5688ae51c992113ceb52edc"
    end
  end

  def install
    bin.install "handdrop"
  end

  test do
    system bin/"handdrop", "discover", "-timeout", "300ms"
  end
end
