class Handdrop < Formula
  desc "Share photos between your PC and phone over Wi-Fi"
  homepage "https://github.com/PedroNascimento09/HandDrop"
  version "1.3.1"
  license "MIT"

  on_macos do
    if Hardware::CPU.arm?
      url "https://github.com/PedroNascimento09/HandDrop/releases/download/v1.3.1/handdrop_1.3.1_darwin_arm64.tar.gz"
      sha256 "cb8f705a058f981bbe9c36429959717d8456c0a7d74bb2eb6b4a21950d32d2ec"
    else
      url "https://github.com/PedroNascimento09/HandDrop/releases/download/v1.3.1/handdrop_1.3.1_darwin_amd64.tar.gz"
      sha256 "ce48193ba4717c7c60bb05026469912fe4425ace1f52689b111b5031bee0e4fe"
    end
  end

  on_linux do
    if Hardware::CPU.arm?
      url "https://github.com/PedroNascimento09/HandDrop/releases/download/v1.3.1/handdrop_1.3.1_linux_arm64.tar.gz"
      sha256 "f16a8cbf332120331b2590357acc5d82bc1bb475191d15dd90b5e520efe30e4c"
    else
      url "https://github.com/PedroNascimento09/HandDrop/releases/download/v1.3.1/handdrop_1.3.1_linux_amd64.tar.gz"
      sha256 "5c1355b0927a1dc4ce167d4b795f02cf2db5d09e5320bd8ca346acf169d3ef59"
    end
  end

  def install
    bin.install "handdrop"
  end

  test do
    system bin/"handdrop", "discover", "-timeout", "300ms"
  end
end
