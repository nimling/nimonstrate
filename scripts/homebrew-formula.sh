#!/bin/sh
set -eu

VERSION="$1"
REPO="${2:-nimling/nimonstrate}"

sums="$(gh release download "$VERSION" --repo "$REPO" --pattern checksums.txt --output -)"

sum() {
    printf '%s\n' "$sums" | awk -v name="nimon-$1.tar.gz" '$2 == name { print $1 }'
}

for target in darwin-arm64 darwin-amd64 linux-arm64 linux-amd64; do
    if [ -z "$(sum "$target")" ]; then
        printf 'release %s has no checksum for nimon-%s.tar.gz\n' "$VERSION" "$target" >&2
        exit 1
    fi
done

base="https://github.com/$REPO/releases/download/$VERSION"

cat <<RUBY
class Nimon < Formula
  desc "Drive a real browser through a feature or a fix and record it to mp4 or gif"
  homepage "https://github.com/$REPO"
  version "${VERSION#v}"
  license "Apache-2.0"

  on_macos do
    on_arm do
      url "$base/nimon-darwin-arm64.tar.gz"
      sha256 "$(sum darwin-arm64)"
    end
    on_intel do
      url "$base/nimon-darwin-amd64.tar.gz"
      sha256 "$(sum darwin-amd64)"
    end
  end

  on_linux do
    on_arm do
      url "$base/nimon-linux-arm64.tar.gz"
      sha256 "$(sum linux-arm64)"
    end
    on_intel do
      url "$base/nimon-linux-amd64.tar.gz"
      sha256 "$(sum linux-amd64)"
    end
  end

  def install
    bin.install "nimon"
    generate_completions_from_executable(bin/"nimon", "completion")
  end

  def caveats
    <<~EOS
      nimon drives a browser you already have, Chromium or Firefox based.
      Install the tools it records with and the Claude Code plugin:
        nimon tools install
        nimon plugin install
    EOS
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/nimon version")
  end
end
RUBY
