class Handdrop < Formula
  desc "Share photos between your PC and phone over Wi-Fi"
  homepage "https://github.com/PedroNascimento09/HandDrop"
  version "0.1.1"
  license "MIT"

  on_macos do
    if Hardware::CPU.arm?
      url "https://github.com/PedroNascimento09/HandDrop/releases/download/v0.1.1/handdrop_0.1.1_darwin_arm64.tar.gz"
      sha256 "9f2553ab718a170c9e62bd50742e5ef686462ce5a2c53efb6cecd8d2dba12233"
    else
      url "https://github.com/PedroNascimento09/HandDrop/releases/download/v0.1.1/handdrop_0.1.1_darwin_amd64.tar.gz"
      sha256 "5e4287dc9b9b5773e899750ede9c6b838d9b1ee6f62f7becc4bfd60b56351b5a"
    end
  end

  on_linux do
    if Hardware::CPU.arm?
      url "https://github.com/PedroNascimento09/HandDrop/releases/download/v0.1.1/handdrop_0.1.1_linux_arm64.tar.gz"
      sha256 "c9db87fb5b2db0afd3966c826fd536c63779960449e2fe37def7f1fb94e7de91"
    else
      url "https://github.com/PedroNascimento09/HandDrop/releases/download/v0.1.1/handdrop_0.1.1_linux_amd64.tar.gz"
      sha256 "eafa0b2ccdd683985bbe2e348cef128b6aca03d2826f5c53d55b1a7c50c0114a"
    end
  end

  def install
    bin.install "handdrop"
  end

  test do
    system bin/"handdrop", "discover", "-timeout", "300ms"
  end
end
