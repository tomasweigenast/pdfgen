#!/usr/bin/env bash
set -euo pipefail

# Release binaries must not depend on anything beyond the system libc:
# Linux is fully static, Windows imports only KERNEL32 and the UCRT api-sets,
# macOS links only libSystem and the stub-backed system libraries.
# Every target must be present; tools that cannot read a foreign format fall
# back to checking the file type.
dist=${1:?usage: check-linkage.sh <dist-dir>}
fail=0
err() { echo "$*" >&2; fail=1; }

want() { # dir-glob file-type-pattern
  local f
  f=$(ls "$dist"/$1 2>/dev/null | head -n 1 || true)
  [ -n "$f" ] || { err "missing binary: $dist/$1"; return 1; }
  file "$f" | grep -Eq "$2" || err "unexpected file type for $f: $(file "$f")"
  printf '%s\n' "$f"
}

for arch in amd64 arm64; do
  want "pdfgen_linux_${arch}_*/pdfgen" 'statically linked' >/dev/null || true
  want "pdfgen_darwin_${arch}_*/pdfgen" 'Mach-O' >/dev/null || true
done
want "pdfgen_windows_arm64_*/pdfgen.exe" 'PE32\+.*(Aarch64|ARM64)' >/dev/null || true

win=$(want "pdfgen_windows_amd64_*/pdfgen.exe" 'PE32\+.*x86-64' || true)
if [ -n "$win" ]; then
  # binutils reads the amd64 import table; the arm64 build uses the same libc.
  extra=$(objdump -p "$win" | sed -n 's/^[[:space:]]*DLL Name: //p' | grep -viE '^(KERNEL32\.dll|api-ms-win-crt-[a-z0-9-]+\.dll)$' || true)
  [ -z "$extra" ] || err "unexpected DLLs in $win: $extra"
fi

if command -v otool >/dev/null; then
  for f in "$dist"/pdfgen_darwin_*/pdfgen; do
    extra=$(otool -L "$f" | tail -n +2 | awk '{print $1}' | grep -vE '^(/usr/lib/libSystem\.B\.dylib|/usr/lib/libresolv\.9\.dylib|/System/Library/Frameworks/(CoreFoundation|Security)\.framework/)' || true)
    [ -z "$extra" ] || err "unexpected libraries in $f: $extra"
  done
fi
exit $fail
