#!/usr/bin/env bash
set -euo pipefail

usage() {
    cat <<'EOF'
Usage: mac-arm64-build-release-all.sh TOOLCHAIN_DIR [OUTPUT_DIR]

Build amd64 and arm64 releases for macOS, Linux, and Windows on an Apple
Silicon Mac using Go 1.20. Prepare TOOLCHAIN_DIR with
fetch-mac-arm64-toolchains.sh first.

OUTPUT_DIR defaults to dist/ beside this script. Each ZIP contains the binary
(FolderChecksum on macOS/Linux, or FolderChecksum.exe on Windows), LICENSE,
and THIRD_PARTY_NOTICES.txt. Existing release ZIPs are replaced only after
all six builds and ZIP operations succeed.

Requires Go 1.20.x on PATH, Xcode Command Line Tools, zip, and the prepared
cross-compilers under TOOLCHAIN_DIR. Compiler paths are fixed by this script.
Linux builds use static musl linking. Windows builds statically link compiler
runtimes, using MSVCRT for amd64 (Windows 7) and UCRT for arm64.

Archive names: FolderChecksum-{mac,linux,windows}-{amd64,arm64}.zip
EOF
}

fail() {
    printf 'Error: %s\n' "$*" >&2
    exit 1
}

if [[ ${1:-} == -h || ${1:-} == --help ]]; then
    usage
    exit 0
fi
[[ $# -ge 1 && $# -le 2 && -n $1 ]] ||
    fail 'Expected TOOLCHAIN_DIR and optional OUTPUT_DIR; see --help.'
[[ $(uname -sm) == 'Darwin arm64' ]] ||
    fail 'This script requires an Apple Silicon Mac.'

script_dir=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd -P)
for notice_file in LICENSE THIRD_PARTY_NOTICES.txt; do
    [[ -s "$script_dir/$notice_file" ]] || fail "Missing or empty release notice: $notice_file"
done
toolchain_dir=$(cd -- "$1" && pwd -P)
output_dir=${2:-"$script_dir/dist"}
go_bin=$(command -v go) || fail 'Go 1.20.x must be installed and on PATH.'
[[ $go_bin == /* ]] || go_bin="$PWD/$go_bin"
[[ -x $go_bin ]] || fail "Go is not executable: $go_bin"
command -v zip >/dev/null || fail 'zip is required.'

go_version=$("$go_bin" env GOVERSION)
case "$go_version" in
    go1.20|go1.20.*) ;;
    *) fail "Go 1.20.x is required for Windows 7 support; found $go_version." ;;
esac

apple_clang=$(xcrun --sdk macosx --find clang) ||
    fail 'Apple Clang from Xcode Command Line Tools is required.'
macos_sdk=$(xcrun --sdk macosx --show-sdk-path) ||
    fail 'The macOS SDK from Xcode Command Line Tools is required.'
targets=(darwin/amd64 darwin/arm64 linux/amd64 linux/arm64 windows/amd64 windows/arm64)
# Keep these package locations in sync with fetch-mac-arm64-toolchains.sh.
compilers=(
    "$apple_clang"
    "$apple_clang"
    "$toolchain_dir/x86_64-unknown-linux-musl/bin/x86_64-linux-musl-gcc"
    "$toolchain_dir/aarch64-unknown-linux-musl/bin/aarch64-linux-musl-gcc"
    "$toolchain_dir/llvm-mingw-msvcrt/bin/x86_64-w64-mingw32-clang"
    "$toolchain_dir/llvm-mingw-20260922-ucrt-macos-universal/bin/aarch64-w64-mingw32-clang"
)

# Check every compiler before starting a build or replacing any release files.
for i in "${!targets[@]}"; do
    compiler=${compilers[$i]}
    [[ -x $compiler ]] ||
        fail "Missing compiler '$compiler' for ${targets[$i]}; prepare TOOLCHAIN_DIR with fetch-mac-arm64-toolchains.sh."
    [[ $compiler != *\"* ]] || fail 'Compiler paths cannot contain double quotes.'
done

mkdir -p -- "$output_dir"
output_dir=$(cd -- "$output_dir" && pwd -P)
stage_dir=$(mktemp -d "$output_dir/.mac-arm64-build-release-all.XXXXXX")
trap 'rm -rf -- "$stage_dir"' EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

cd -- "$script_dir"
archives=()
for i in "${!targets[@]}"; do
    target=${targets[$i]}
    target_os=${target%/*}
    target_arch=${target#*/}
    archive_os=$target_os
    binary_name=FolderChecksum
    ldflags='-s -w'
    sdkroot=''

    case "$target_os" in
        # Use "mac" instead of "darwin" for zip file names.
        darwin) archive_os=mac; sdkroot=$macos_sdk ;;
        linux|windows) ldflags+=' -linkmode=external -extldflags=-static' ;;
    esac
    if [[ $target_os == windows ]]; then
        binary_name+=.exe
    fi

    target_dir="$stage_dir/$target_os-$target_arch"
    archive_name="FolderChecksum-$archive_os-$target_arch.zip"
    mkdir -p -- "$target_dir"
    printf 'Building %s with %s\n' "$target" "${compilers[$i]}"
    # Quote CC for Go's compiler-command parser, including paths with spaces.
    SDKROOT="$sdkroot" CGO_ENABLED=1 GOOS="$target_os" GOARCH="$target_arch" GOAMD64=v1 \
        CC="\"${compilers[$i]}\"" \
        "$go_bin" build -mod=readonly -trimpath -buildvcs=false \
        -ldflags "$ldflags" -o "$target_dir/$binary_name" .
    cp -- "$script_dir/LICENSE" "$script_dir/THIRD_PARTY_NOTICES.txt" "$target_dir/"
    (cd -- "$target_dir" && zip -q "$stage_dir/$archive_name" \
        "$binary_name" LICENSE THIRD_PARTY_NOTICES.txt)
    archives+=("$archive_name")
done

# Publish only after all six builds and ZIP operations have succeeded.
for archive_name in "${archives[@]}"; do
    mv -f -- "$stage_dir/$archive_name" "$output_dir/$archive_name"
    printf 'Created %s\n' "$output_dir/$archive_name"
done
