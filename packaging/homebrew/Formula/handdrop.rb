class Handdrop < Formula
  desc "Share files between your PC and phone over Wi-Fi"
  homepage "https://github.com/PedroNascimento09/HandDrop"
  version "0.1.7"
  license "MIT"

  on_macos do
    if Hardware::CPU.arm?
      url "https://github.com/PedroNascimento09/HandDrop/releases/download/v0.1.7/handdrop_0.1.7_darwin_arm64.tar.gz"
      sha256 "1ceef002b1ec67d0e9843b137ef89a057ccd7dfa95996b225038551051333159"
    else
      url "https://github.com/PedroNascimento09/HandDrop/releases/download/v0.1.7/handdrop_0.1.7_darwin_amd64.tar.gz"
      sha256 "1546a85c9152d2f076043ccde0809f1575caf1b139c7981acf54f2fd06a0deef"
    end
  end

  on_linux do
    if Hardware::CPU.arm?
      url "https://github.com/PedroNascimento09/HandDrop/releases/download/v0.1.7/handdrop_0.1.7_linux_arm64.tar.gz"
      sha256 "b729d024087193a77892b91627ec88c3c634a84a12e7a949bdf583108e778713"
    else
      url "https://github.com/PedroNascimento09/HandDrop/releases/download/v0.1.7/handdrop_0.1.7_linux_amd64.tar.gz"
      sha256 "2e562cb8edcb039b76c617754666de21cbb97be9104ffca494e4c70b34010a46"
    end
  end

  def install
    bin.install "handdrop"
  end

  test do
    system bin/"handdrop", "discover", "-timeout", "300ms"
  end
end
