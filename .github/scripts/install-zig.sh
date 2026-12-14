#!/usr/bin/env bash
set -euo pipefail

# Installs the pinned zig used as the C/C++ cross compiler for release builds
# and the container image. The host must be linux/amd64 or linux/arm64.
# Keep ZIG_VERSION in step with CLAUDE.md.
ZIG_VERSION=0.14.1
ZIG_SHA256_X86_64=24aeeec8af16c381934a6cd7d95c807a8cb2cf7df9fa40d359aa884195c4716c
ZIG_SHA256_AARCH64=f7a654acc967864f7a050ddacfaa778c7504a0eca8d2b678839c21eea47c992b

dest=${1:?usage: install-zig.sh <install-dir>}
case "$(uname -m)" in
  x86_64) arch=x86_64 sha=$ZIG_SHA256_X86_64 ;;
  aarch64|arm64) arch=aarch64 sha=$ZIG_SHA256_AARCH64 ;;
  *) echo "unsupported host architecture: $(uname -m)" >&2; exit 1 ;;
esac
archive="zig-${arch}-linux-${ZIG_VERSION}.tar.xz"
mkdir -p "$dest"
curl --fail --silent --show-error --location --retry 3 \
  --output "$dest/$archive" "https://ziglang.org/download/${ZIG_VERSION}/${archive}"
echo "${sha}  $dest/$archive" | sha256sum --check --strict
tar -xJf "$dest/$archive" -C "$dest" --strip-components=1
rm "$dest/$archive"
"$dest/zig" version | grep -Fx "$ZIG_VERSION"
if [ -n "${GITHUB_PATH:-}" ]; then
  echo "$dest" >> "$GITHUB_PATH"
fi
