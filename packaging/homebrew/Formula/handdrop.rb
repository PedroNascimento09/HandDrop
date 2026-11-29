class Handdrop < Formula
  desc "Share photos between your PC and phone over Wi-Fi"
  homepage "https://github.com/PedroNascimento09/HandDrop"
  version "0.1.2"
  license "MIT"

  on_macos do
    if Hardware::CPU.arm?
      url "https://github.com/PedroNascimento09/HandDrop/releases/download/v0.1.2/handdrop_0.1.2_darwin_arm64.tar.gz"
      sha256 "0ba3281cfee93fcd7db4dc5f915ff566c72a03ed67199f39e203a576b7df5f4a"
    else
      url "https://github.com/PedroNascimento09/HandDrop/releases/download/v0.1.2/handdrop_0.1.2_darwin_amd64.tar.gz"
      sha256 "bd060a222a2a231b87293d8f9dfd9aef4e8db430d7b39215650ebbfdd9aa0dfc"
    end
  end

  on_linux do
    if Hardware::CPU.arm?
      url "https://github.com/PedroNascimento09/HandDrop/releases/download/v0.1.2/handdrop_0.1.2_linux_arm64.tar.gz"
      sha256 "22a7ee50bc650d20181616e44d3b81db8ec143135e5ba0fb77b95e73403e4ae0"
    else
      url "https://github.com/PedroNascimento09/HandDrop/releases/download/v0.1.2/handdrop_0.1.2_linux_amd64.tar.gz"
      sha256 "7c9a41319986fe1fd02731e97f155a9982d68aab3fc31b12b046802ef80609b5"
    end
  end

  def install
    bin.install "handdrop"
  end

  test do
    system bin/"handdrop", "discover", "-timeout", "300ms"
  end
end
