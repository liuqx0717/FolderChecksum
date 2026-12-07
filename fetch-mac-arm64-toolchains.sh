#!/usr/bin/env bash
set -euo pipefail

usage() {
    cat <<'EOF'
Usage: fetch-mac-arm64-toolchains.sh TOOLCHAIN_DIR

Download Linux musl and Windows LLVM-MinGW cross-compilers on Apple Silicon,
then rebuild the Windows amd64 runtimes for MSVCRT and Windows 7.
TOOLCHAIN_DIR is created if needed. The extracted toolchain and source
directories must not already exist. Downloads and rebuild sources are retained.

Requires Xcode Command Line Tools, CMake, GNU Make, Python 3, Git, curl, and tar.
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
[[ $# -eq 1 && -n $1 ]] || fail 'Expected a toolchain directory; see --help.'
[[ $(uname -s) == Darwin && $(uname -m) == arm64 ]] ||
    fail 'This script requires an Apple Silicon macOS host.'
mkdir -p -- "$1"
toolchain_dir=$(cd -- "$1" && pwd -P)

# Keep these package locations in sync with mac-arm64-build-release-all.sh.
linux_amd64_url=https://github.com/messense/homebrew-macos-cross-toolchains/releases/download/v15.2.0/x86_64-unknown-linux-musl-aarch64-darwin.tar.gz
linux_arm64_url=https://github.com/messense/homebrew-macos-cross-toolchains/releases/download/v15.2.0/aarch64-unknown-linux-musl-aarch64-darwin.tar.gz
windows_ucrt_url=https://github.com/mstorsjo/llvm-mingw/releases/download/20260922/llvm-mingw-20260922-ucrt-macos-universal.tar.xz
linux_amd64_dir="$toolchain_dir/x86_64-unknown-linux-musl"
linux_arm64_dir="$toolchain_dir/aarch64-unknown-linux-musl"
windows_ucrt_dir="$toolchain_dir/llvm-mingw-20260922-ucrt-macos-universal"
windows_msvcrt_dir="$toolchain_dir/llvm-mingw-msvcrt"
linux_amd64_archive="$toolchain_dir/${linux_amd64_url##*/}"
linux_arm64_archive="$toolchain_dir/${linux_arm64_url##*/}"
windows_ucrt_archive="$toolchain_dir/${windows_ucrt_url##*/}"
llvm_mingw_repo=https://github.com/mstorsjo/llvm-mingw.git
llvm_mingw_commit=0eca5ac93da14a74bc81c249e841356ececc5d95 # 20260922
llvm_mingw_source_dir="$toolchain_dir/llvm-mingw-source"

for directory in "$linux_amd64_dir" "$linux_arm64_dir" "$windows_ucrt_dir" \
    "$windows_msvcrt_dir" "$llvm_mingw_source_dir"; do
    [[ ! -e $directory && ! -L $directory ]] ||
        fail "Directory already exists: $directory. Choose a fresh toolchain directory."
done

fetch_toolchain() {
    local url=$1 archive=$2 destination=$3
    curl --fail --location --retry 3 --output "$archive" "$url"
    mkdir -p -- "$destination"
    tar -xf "$archive" -C "$destination" --strip-components=1
}

fetch_toolchain "$linux_amd64_url" "$linux_amd64_archive" "$linux_amd64_dir"
fetch_toolchain "$linux_arm64_url" "$linux_arm64_archive" "$linux_arm64_dir"
fetch_toolchain "$windows_ucrt_url" "$windows_ucrt_archive" "$windows_ucrt_dir"

# Only the x86_64 runtimes in this separate copy are rebuilt. Windows arm64
# continues to use the original UCRT package.
cp -R "$windows_ucrt_dir" "$windows_msvcrt_dir"
git init "$llvm_mingw_source_dir"
git -C "$llvm_mingw_source_dir" remote add origin "$llvm_mingw_repo"
git -C "$llvm_mingw_source_dir" fetch --depth 1 origin "$llvm_mingw_commit"
git -C "$llvm_mingw_source_dir" checkout --detach FETCH_HEAD
cd -- "$llvm_mingw_source_dir"

# Fetch the mingw-w64 and LLVM sources needed by the runtime builds below,
# while reusing the downloaded compiler binaries instead of rebuilding LLVM.
CHECKOUT_ONLY=1 ./build-mingw-w64.sh
CHECKOUT_ONLY=1 ./build-llvm.sh

export TOOLCHAIN_ARCHS=x86_64 ARCHS=x86_64 CLEAN=1
CORES=$(getconf _NPROCESSORS_ONLN)
export CORES
export CMAKE_GENERATOR='Unix Makefiles'
./build-mingw-w64.sh "$windows_msvcrt_dir" \
    --with-default-msvcrt=msvcrt --with-default-win32-winnt=0x601
./build-compiler-rt.sh "$windows_msvcrt_dir"
./build-libcxx.sh "$windows_msvcrt_dir"
./build-mingw-w64-libraries.sh "$windows_msvcrt_dir"
./build-openmp.sh "$windows_msvcrt_dir"

printf 'Prepared toolchains in %s\n' "$toolchain_dir"
