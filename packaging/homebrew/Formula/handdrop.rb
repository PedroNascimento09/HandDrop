class Handdrop < Formula
  desc "Share photos between your PC and phone over Wi-Fi"
  homepage "https://github.com/PedroNascimento09/HandDrop"
  version "0.1.0"
  license "MIT"

  on_macos do
    if Hardware::CPU.arm?
      url "https://github.com/PedroNascimento09/HandDrop/releases/download/v0.1.0/handdrop_0.1.0_darwin_arm64.tar.gz"
      sha256 "51f0fbc4e4bd647f00466416870deba29a03818fdf462092faf357d6df9e471f"
    else
      url "https://github.com/PedroNascimento09/HandDrop/releases/download/v0.1.0/handdrop_0.1.0_darwin_amd64.tar.gz"
      sha256 "43a637e2d870a3b4439c10b47fb9a770f1598bac54c53305507bf1b20f7133b9"
    end
  end

  on_linux do
    if Hardware::CPU.arm?
      url "https://github.com/PedroNascimento09/HandDrop/releases/download/v0.1.0/handdrop_0.1.0_linux_arm64.tar.gz"
      sha256 "6edd5a8be59b70df7760c2e24ddc68d46a09fc0bcdf28e95e39c74fbc23aa93e"
    else
      url "https://github.com/PedroNascimento09/HandDrop/releases/download/v0.1.0/handdrop_0.1.0_linux_amd64.tar.gz"
      sha256 "ccb4593a786d5bb6fc762810947b0d82c349883cdbc2afaa5f04c0921e370f2a"
    end
  end

  def install
    bin.install "handdrop"
  end

  test do
    system bin/"handdrop", "discover", "-timeout", "300ms"
  end
end
