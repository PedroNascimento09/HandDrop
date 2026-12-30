class Handdrop < Formula
  desc "Share files between your PC and phone over Wi-Fi"
  homepage "https://github.com/PedroNascimento09/HandDrop"
  version "0.1.7"
  license "MIT"

  on_macos do
    if Hardware::CPU.arm?
      url "https://github.com/PedroNascimento09/HandDrop/releases/download/v0.1.7/handdrop_0.1.7_darwin_arm64.tar.gz"
      sha256 "18cddfeb9708bba0b68150691e14c5f4d33911cc07945a8f1cb11fe033ce1fd7"
    else
      url "https://github.com/PedroNascimento09/HandDrop/releases/download/v0.1.7/handdrop_0.1.7_darwin_amd64.tar.gz"
      sha256 "d3fe65916e4718e3bfb1145e84197c01fd239da9c20a7525686d4060b4577b4e"
    end
  end

  on_linux do
    if Hardware::CPU.arm?
      url "https://github.com/PedroNascimento09/HandDrop/releases/download/v0.1.7/handdrop_0.1.7_linux_arm64.tar.gz"
      sha256 "0ed361495fec3ef03e12c0ff481b3f1d163aa84b669929bb485b2dfb0a1a84cc"
    else
      url "https://github.com/PedroNascimento09/HandDrop/releases/download/v0.1.7/handdrop_0.1.7_linux_amd64.tar.gz"
      sha256 "2c068200d7cc60e2808e4cebbc4ebae4e477907bf2061945eb4ebfe93a5a12d0"
    end
  end

  def install
    bin.install "handdrop"
  end

  test do
    system bin/"handdrop", "discover", "-timeout", "300ms"
  end
end
