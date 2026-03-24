# Homebrew formula for cctail.
# This file is a template intended to be hosted in a Homebrew tap at:
#   https://github.com/yuyamada/homebrew-tap
#
# Installation via tap:
#   brew tap yuyamada/tap
#   brew install cctail
#
# To update the sha256 hash after a new release, run:
#   curl -sL https://github.com/yuyamada/cctail/archive/refs/tags/vX.Y.Z.tar.gz | shasum -a 256
class Cctail < Formula
  desc "TUI viewer for Claude Code session logs"
  homepage "https://github.com/yuyamada/cctail"
  url "https://github.com/yuyamada/cctail/archive/refs/tags/v0.1.0.tar.gz"
  sha256 "REPLACE_WITH_ACTUAL_SHA256_AFTER_RELEASE"
  license "MIT"
  head "https://github.com/yuyamada/cctail.git", branch: "main"

  depends_on "go" => :build

  def install
    system "go", "build", *std_go_args(ldflags: "-s -w -X main.version=#{version}"), "."
  end

  test do
    # cctail exits non-zero when no session file is found, but --version should succeed.
    assert_match version.to_s, shell_output("#{bin}/cctail --version")
  end
end
