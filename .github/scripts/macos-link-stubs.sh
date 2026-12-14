#!/usr/bin/env bash
set -euo pipefail

# zig ships libSystem but no macOS SDK. The Go standard library asks the
# linker for libresolv and the CoreFoundation and Security frameworks
# (crypto/x509 root verification), and binds their symbols at run time, so
# empty-ish text stubs that name the same install paths are enough to link.
dest=${1:?usage: macos-link-stubs.sh <dir>}
mkdir -p "$dest/CoreFoundation.framework" "$dest/Security.framework"

stub() { # file install-name symbols...
  local file=$1 name=$2 symbols=
  shift 2
  for s in "$@"; do symbols+="'_$s', "; done
  cat > "$file" <<TBD
--- !tapi-tbd
tbd-version:     4
targets:         [ x86_64-macos, arm64-macos ]
install-name:    '$name'
current-version: 1
exports:
  - targets:         [ x86_64-macos, arm64-macos ]
    symbols:         [ ${symbols%, } ]
...
TBD
}

stub "$dest/libresolv.tbd" /usr/lib/libresolv.9.dylib
stub "$dest/CoreFoundation.framework/CoreFoundation.tbd" \
  /System/Library/Frameworks/CoreFoundation.framework/Versions/A/CoreFoundation \
  CFArrayAppendValue CFArrayCreateMutable CFArrayGetCount CFArrayGetValueAtIndex \
  CFDataCreate CFDataGetBytePtr CFDataGetLength CFDateCreate \
  CFDictionaryGetValueIfPresent CFEqual CFErrorCopyDescription CFErrorGetCode \
  CFNumberGetValue CFRelease CFStringCreateExternalRepresentation CFStringCreateWithBytes
stub "$dest/Security.framework/Security.tbd" \
  /System/Library/Frameworks/Security.framework/Versions/A/Security \
  SecCertificateCopyData SecCertificateCreateWithData SecPolicyCreateSSL \
  SecTrustCopyCertificateChain SecTrustCreateWithCertificates SecTrustEvaluate \
  SecTrustEvaluateWithError SecTrustSetVerifyDate
