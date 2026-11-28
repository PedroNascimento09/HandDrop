class Handdrop < Formula
  desc "Share photos between your PC and phone over Wi-Fi"
  homepage "https://github.com/PedroNascimento09/HandDrop"
  version "0.1.0"
  license "MIT"

  on_macos do
    if Hardware::CPU.arm?
      url "https://github.com/PedroNascimento09/HandDrop/releases/download/v0.1.0/handdrop_0.1.0_darwin_arm64.tar.gz"
      sha256 "1cebf7f75ee3a3e7e23d6a08f96b0c0960beb79e969134fd7c9c5d1c96001c59"
    else
      url "https://github.com/PedroNascimento09/HandDrop/releases/download/v0.1.0/handdrop_0.1.0_darwin_amd64.tar.gz"
      sha256 "a40da1e7b0cba9fd0aded356e56c953a19590800fdc46ae1886580978a5ee900"
    end
  end

  on_linux do
    if Hardware::CPU.arm?
      url "https://github.com/PedroNascimento09/HandDrop/releases/download/v0.1.0/handdrop_0.1.0_linux_arm64.tar.gz"
      sha256 "1e615070522e71591e8c54bd5fac20c8ce88aeaa81fd47e6e83070d796e0fc18"
    else
      url "https://github.com/PedroNascimento09/HandDrop/releases/download/v0.1.0/handdrop_0.1.0_linux_amd64.tar.gz"
      sha256 "1c4f75031633ceda0945a3586a508e15d87f5dc3d6f0cbf6c3bac2689fc1b40f"
    end
  end

  def install
    bin.install "handdrop"
  end

  test do
    system bin/"handdrop", "discover", "-timeout", "300ms"
  end
end
