[![CI](https://github.com/liuqx0717/FolderChecksum/actions/workflows/ci.yml/badge.svg)](https://github.com/liuqx0717/FolderChecksum/actions/workflows/ci.yml)

# Overview

This tool saves the current information of a folder to a database file.
Later the database file can be used to track the changes in that folder.
Metadata changes (modify/access time, permissions, etc) are ignored.

## Usage

```
    FolderChecksum [OPTIONS] <rootdir> [<prefix>...]
```

The list of new/changed/deleted files are written to `stdout`. The logs 
are written to `stderr`.

When `-update` is **not** used, this tool compares the content of the folder
with the database file (by default `<rootdir>/.checksum.db`), then outputs
the list of new/changed/deleted files.

When `-update` is used, this tool outputs the list of new/changed/deleted
files and updates the database file with the current content of the folder.

Path comparisons are **always case-sensitive**, even on case-insensitive
filesystems. Use the exact on-disk casing for `<prefix>` and `<dbfile>`.

Regex patterns are case-sensitive by default; an explicit `(?i)` enables
case-insensitive pattern matching.

Always use slash (`/`) as the path separator in `<prefix>`, even on Windows.

By default this tool uses multiple threads to read the files. Please use
`-j 1` when scanning a folder on HDD.

## Example

Create a database file for this repo.

```
$ ./FolderChecksum -update ./
20:22:33 [INFO]  Using database file: .checksum.db
20:22:33 [INFO]  (worker 7) skipped: .checksum.db
new: .git/HEAD
new: .git/COMMIT_EDITMSG
...
new: worker_test.go
new: go.sum
20:22:34 [INFO]  stats: numFilesNew=176 numFilesChanged=0 numFilesDeleted=0 numFilesUnchanged=0 numVisitedFlagsCleared=176
```

Make some changes in this folder, then compare the current folder with
the database file created above.

```
$ ./FolderChecksum ./        
20:36:43 [INFO]  Using database file: .checksum.db
20:36:43 [INFO]  (worker 10) skipped: .checksum.db
changed: .git/ORIG_HEAD
changed: .git/index
...
deleted: worker.go
deleted: worker_test.go
20:36:43 [INFO]  stats: numFilesNew=0 numFilesChanged=10 numFilesDeleted=3 numFilesUnchanged=171 numVisitedFlagsCleared=0
```

Only scan the sub-folder `.git/logs`.

```
$ ./FolderChecksum ./ .git/logs
20:37:14 [INFO]  Using database file: .checksum.db
changed: .git/logs/HEAD
changed: .git/logs/refs/heads/main
20:37:14 [INFO]  stats: numFilesNew=0 numFilesChanged=2 numFilesDeleted=0 numFilesUnchanged=2 numVisitedFlagsCleared=0
```

Update the database with the current content of the folder.

```
$ ./FolderChecksum -update ./  
20:38:45 [INFO]  Using database file: .checksum.db
20:38:45 [INFO]  (worker 1) skipped: .checksum.db
changed: .git/index
changed: .git/logs/refs/heads/main
...
deleted: worker.go
deleted: worker_test.go
20:38:45 [INFO]  stats: numFilesNew=0 numFilesChanged=10 numFilesDeleted=3 numFilesUnchanged=171 numVisitedFlagsCleared=181
```

By default the database file `.checksum.db` is located under the specified
folder. So in the example above, the tool is using `.checksum.db` created
in this repo.

# Symbolic links

Symlinks in `<rootdir>` and an explicitly selected `<prefix>` are always
resolved normally to reach the starting file or folder. The `-followlinks`
flag only controls symlinks encountered while traversing that starting
folder: they are skipped by default; when `-followlinks` is specified they
are followed (as if the target file/folder itself sits there).

When following a symlink that points to another symlink, the chain is
resolved to its final target. For example, `a -> b -> file` makes `a` behave
like `file`; if the final target is a folder, its contents are scanned
recursively. The operating system's link-resolution limits still apply,
so an excessively long chain can fail even if it has no cycle.

If traversal follows a broken link or enters a cycle, the scan stops with
an error and a nonzero exit status. This includes a link pointing to itself,
chains such as `a -> b -> a`, and directory links that lead back to a
directory already in the current traversal path (for example,
`subdir/back -> ..`).

# Checksum algorithm

Use `-checksum auto|sha1|md5` to select the checksum algorithm. The default
is `auto`:

- If `<dbfile>` contains saved checksums, use the length of the first
  nonempty checksum returned by the database: 32 hexadecimal characters
  means MD5, and 40 means SHA-1. Entries with NULL or empty checksums are
  skipped, and selection stops as soon as a nonempty checksum is found.
  In a database containing both MD5 and SHA-1 checksums (caused by `-update`
  on a subfile/subfolder with a different algorithm), files saved with the
  other algorithm produce `changed` entries when compared.
- If there are no saved checksums (including a database created with
  `-sizeonly`), or the first nonempty checksum has an unrecognized length,
  choose based on the OS, architecture, and CPU features that Go 1.20's
  implementation can use, as described below.
- Auto mode logs the selected algorithm and the reason at INFO level on
  `stderr`.

Manually specifying `-checksum sha1` or `-checksum md5` always uses that
algorithm. If saved checksums use a different algorithm, they are treated
as checksum mismatches and produce `changed` entries, even when the file
contents have not changed.

Checksums are calculated only when necessary: when `-update` is *not*
used, the tool avoids reading file contents if a checksum is not needed
to determine the result:
- if the database has no record for the file's relative path (reported as
  `new`), or
- if the file's size differs from the stored size (reported as `changed`).

`-sizeonly` skips all checksum calculation, with or without `-update`,
and only compares file sizes.

Each file is protected only while its checksum is being calculated, and is
released immediately after the read and validation finish. Files already
scanned can change while the rest of the scan continues; those changes are
left for the next scan. This is not a snapshot of the entire folder. When
saving a checksum, the tool uses the size from the same protected read, so
it's correct even if the file changed between directory traversal and opening
it.

- On Windows, the file is opened with
  [read sharing only](https://learn.microsoft.com/en-us/windows/win32/api/fileapi/nf-fileapi-createfilew),
  preventing conflicting write/delete opens (including rename) until it is
  closed. An existing writable handle prevents the checksum read from starting.
- On macOS and Linux, the tool takes a shared, nonblocking `flock` lock.
  These locks are advisory: writers must honor the same locking protocol.
  To catch ordinary writes that bypass the lock, the tool also compares file
  size, modification time, and change time before and after reading, and
  checks the number of bytes read. These checks cannot guarantee consistency
  against every uncooperative writer or on filesystems with limited timestamp
  precision. Use a filesystem snapshot or pause writers when that guarantee
  is required.

If protection cannot be acquired, reading fails, or a change is detected
during the read, the scan exits with an error and its database updates are
not committed. Retry after the writer finishes. Files whose contents do not
need to be read, including all files under `-sizeonly`, are not locked.
Timestamps are used only to validate a checksum read, not to report changes
between scans.

Hashing uses Go's standard library. The table below describes normal
Go 1.20 builds for the six supported release targets:

| os | arch | md5 | sha1 |
| --- | --- | --- | --- |
| macOS (`darwin`) | `amd64` | Optimized scalar assembly | AVX2 when available; otherwise scalar assembly |
| macOS (`darwin`) | `arm64` | Optimized scalar assembly | Dedicated SHA-1 instructions on Apple Silicon |
| Linux | `amd64` | Optimized scalar assembly | AVX2 when available; otherwise scalar assembly |
| Linux | `arm64` | Optimized scalar assembly | Dedicated SHA-1 instructions when available; otherwise generic Go implementation |
| Windows | `amd64` | Optimized scalar assembly | AVX2 when available; otherwise scalar assembly |
| Windows | `arm64` | Optimized scalar assembly | Generic Go implementation, even if the CPU has SHA-1 instructions |

The SHA-1 AVX2 path requires AVX2, BMI1, and BMI2 CPU support; short inputs
and remaining blocks use scalar assembly. Go 1.20's MD5 implementation
does not use AVX2, and its SHA-1 implementation does not use the dedicated
x86 SHA extensions.

When the first nonempty checksum is absent or has an unrecognized length,
auto selection follows these implementations:

- On macOS, Linux, and Windows `amd64`, use SHA-1 when AVX2, BMI1, and BMI2
  are all available; otherwise use MD5. Dedicated x86 SHA instructions
  are not required and do not affect this choice.
- On macOS and Linux `arm64`, use SHA-1 when SHA-1 instructions are
  available to Go; otherwise use MD5.
- On Windows `arm64`, use MD5 because Go 1.20's SHA-1 implementation is
  generic, even on CPUs with SHA-1 instructions.

CPU features disabled through `GODEBUG` are treated as unavailable.

# The database file

The schema of the database is simple. Each file has 4 columns -- `path`,
`size`, `checksum`, `visited`.

```
sqlite> select * from files where not path like ".git%";
path                   size   checksum                          visited
---------------------  -----  --------------------------------  -------
README.md              241    4d15b0cb8ec5a16e5ec8a33e8d0505b2  0      
go.sum                 177    b8196035843a5c84f5055fca95b27126  0      
fs_test.go             5713   8abf900b5a79a29085eaac71a5b93fba  0      
...
```

`path` is always separated by `'/'` (even on Windows), so the database
file generated on one platform can be used later on different platforms.
`visited` is used internally to detect deleted files. 

The database is always updated in a single transaction, i.e., updated
atomically in each invocation of the tool. Running multiple instances of
this tool on the same database file is **NOT** recommended (SQLite only
supports 1 concurrent write transaction anyway).

# Full usage

Note that part of the help message is generated using runtime information
(number of CPU cores, path separator `'/'` or `'\'`, etc.). To get the most
accurate help message on your system, please use `-h` by yourself.

```
Usage:

  FolderChecksum [OPTIONS] <rootdir> [<prefix>...]

  Calculate the checksums of <rootdir>'s subfiles, compare them against
  the checksums stored in <dbfile>, and update <dbfile> when -update is
  used.

  Path comparisons are always case-sensitive, even on case-insensitive
  filesystems. Use the exact on-disk casing for <prefix> and <dbfile>.

  Regex patterns are case-sensitive by default; an explicit (?i) enables
  case-insensitive pattern matching.

  Always use slash (/) as the path separator in <prefix>, even on Windows.

Positional Arguments:

  <rootdir>
        The root folder to calculate the checksums. For each subfile, the
        path relative to <rootdir>, the size, and the checksum will be
        stored into <dbfile>. <rootdir> must be a folder.

  <prefix>
        Only process some of the files in <rootdir> whose relative path
        starts with <prefix>. If multiple <prefix> are specified, the
        user must make sure they are not overlapping with each other,
        otherwise some assertions will be triggered. E.g., a/b and a/b/c
        are overlapping, but a/b/c and a/b/d are not. Slash (/) should
        always be used as the path separator in <prefix>, even on Windows.
        For each specified <prefix>, the tool will perform:
          1. Clean the path to the shortest form.
          2. In the filesystem, recursively scan the entire subfolder if
             it's a folder, or scan the single file if it's a file. If it
             doesn't exist, go to step 3 directly.
          3. In the database, check the single entry '<prefix>' and all
             the entries that start with '<prefix>/' to detect deleted files
             (which were not visited in step 2).

Options:

  -checksum string
        Choose auto, sha1, or md5. Auto uses the first nonempty saved
        checksum's length (32 for md5, 40 for sha1). If absent or unknown,
        choose sha1 on amd64 with AVX2 + BMI1 + BMI2, or supported arm64
        OSes with SHA-1 instructions. Otherwise use md5, including on
        Windows arm64 where Go 1.20 uses generic SHA-1.
        Auto logs the chosen algorithm and reason. If a manually
        specified algorithm differs from the saved checksums, they are
        treated as checksum mismatches and produce 'changed' entries.
        Ignored with -sizeonly.
         (default "auto")
  -dbfile string
        Set database file name. If it doesn't contain any '/', the file
        will be put into <rootdir> and will be automatically added to the
        <exclude> list. If it contains at least one '/', the file will be
        located using the path (for absolute paths) or current working
        directory (for relative paths).
         (default ".checksum.db")
  -exclude string
        Append a regex pattern string to the <exclude> list. This option
        may be repeated. See Pattern Matching section for more details.
  -followlinks
        Follow symlinks encountered during traversal (skipped by default).
        Resolve chains to their final target; scan linked folders
        recursively. Broken links or link/directory cycles stop the scan
        with an error. Symlinks in <rootdir> and <prefix> are always
        resolved normally.
  -include string
        Append a regex pattern string to the <include> list. This option
        may be repeated. See Pattern Matching section for more details.
  -j int
        Set the number of workers to parallelly read the files. For SSD
        only. Use 1 if <rootdir> is on a HDD.
         (default 16)
  -loglevel int
        Set log level (ERROR=0, WARNING=1, INFO=2, DEBUG=3). Logs greater
        than or equal to this level will be printed to stderr.
         (default 2)
  -sizeonly
        Detect changes only by checking file sizes (instead of checksums).
  -update
        Update the <dbfile>. By default this tool only compares current
        <rootdir> against <dbfile> without modifying <dbfile>.
  -version
        Display version number and exit.

Pattern Matching:

  Use -exclude (or -include) to append a regex pattern to <exlude> (or
  <include>) list. Repeat them to add multiple patterns.

  Regex patterns are case-sensitive by default; an explicit '(?i)' enables
  case-insensitive pattern matching.

  The files that match any of the patterns in <exclude> list AND match
  none of the patterns in <include> list, will be excluded; otherwise
  they will be included. Excluded files will be treated as if they don't
  exist in the folder. Previously recorded files that are now excluded
  will also be reported as deleted.

  The file paths relative to <rootdir> are matched against the patterns.
  For example, suppose <rootdir> is /path/to/dir which contains:
    /path/to/dir/file1
    /path/to/dir/subdir1/file1
    /path/to/dir/subdir2/
  Then these paths will be tested against the patterns:
    file1
    subdir1/file1
  Note that only files are tested (folders are ignored). Also note that
  slash (/) should always be used as the path separator in patterns, even
  on Windows.

  This tool will automatically add a leading '^' and trailing '$' for each
  specified pattern.
```

# Build

## Build native binary

SQLite requires CGO, you need to have a default C compiler on your system.

```sh
cd /path/to/FolderChecksum
go build
# FolderChecksum should appear.
```

## Cross-compile all six releases on an Apple Silicon Mac

SQLite requires CGO, so each target needs a C compiler. Install Go 1.20.x
on `PATH`, Xcode Command Line Tools, CMake, GNU Make, Python 3, Git, `curl`,
`tar`, and `zip`. Keep Go 1.20 for Windows 7 support.

Prepare the cross-compilers once with
[`fetch-mac-arm64-toolchains.sh`](fetch-mac-arm64-toolchains.sh), then build:

```sh
cd /path/to/FolderChecksum
# Select your Go 1.20 environment first (e.g. source ~/go-1.20).
./fetch-mac-arm64-toolchains.sh "$HOME/bin/toolchains"
./mac-arm64-build-release-all.sh "$HOME/bin/toolchains"
```

The fetch script downloads the Linux musl toolchains and LLVM-MinGW, then
rebuilds the Windows amd64 runtimes for MSVCRT and Windows 7. It creates
the supplied toolchain directory if needed, but the extracted toolchain
and source directories must not already exist. Downloads, extracted files,
and rebuild sources are retained there. Reuse the prepared toolchains for
later builds; skip the fetch step if they are already available.

[`mac-arm64-build-release-all.sh`](mac-arm64-build-release-all.sh) requires
`TOOLCHAIN_DIR` and accepts an optional `OUTPUT_DIR`, which defaults to
`dist/` beside the script:

```sh
./mac-arm64-build-release-all.sh "$HOME/bin/toolchains" /path/to/releases
```

The build script uses Go from `PATH` and fixed compiler paths. Paths below
are relative to `TOOLCHAIN_DIR`, except for Apple Clang. The compiler and SDK
for macOS targets are selected using `xcrun`:

| Target | Compiler |
| --- | --- |
| macOS amd64 / arm64 | Apple Clang from Xcode Command Line Tools |
| Linux amd64 | `x86_64-unknown-linux-musl/bin/x86_64-linux-musl-gcc` |
| Linux arm64 | `aarch64-unknown-linux-musl/bin/aarch64-linux-musl-gcc` |
| Windows amd64 | `llvm-mingw-msvcrt/bin/x86_64-w64-mingw32-clang` |
| Windows arm64 | `llvm-mingw-20260922-ucrt-macos-universal/bin/aarch64-w64-mingw32-clang` |

The Linux targets use the Apple Silicon musl toolchains from
[macOS cross-toolchains v15.2.0](https://github.com/messense/homebrew-macos-cross-toolchains/releases/tag/v15.2.0)
and link statically. Windows arm64 uses the macOS universal UCRT package from
[LLVM-MinGW 20260922](https://github.com/mstorsjo/llvm-mingw/releases/tag/20260922).
Windows amd64 uses `llvm-mingw-msvcrt`, a separate copy whose x86_64 runtimes
are rebuilt against MSVCRT with a Windows 7 API baseline. Its executable
uses Windows' built-in `msvcrt.dll` and does not require a UCRT installation.
Windows compiler runtimes are linked statically.

The script creates six ZIP files named
`FolderChecksum-{mac,linux,windows}-{amd64,arm64}.zip`. Each contains one
binary at its root: `FolderChecksum` on macOS/Linux or `FolderChecksum.exe`
on Windows, along with `LICENSE` and `THIRD_PARTY_NOTICES.txt`. Both notice
files must be present and nonempty before building. Existing release ZIPs
are replaced after all six builds and ZIP operations succeed. Temporary
build files are removed when the script exits.

## Run all unit tests

```sh
cd /path/to/FolderChecksum
go test .
```

## Continuous integration

[GitHub Actions](.github/workflows/ci.yml) builds and tests natively on Linux,
Windows, and macOS for pushes and pull requests. It selects Go 1.20 from
`go.mod`, enables CGO with each runner's native C compiler, and runs:

```sh
go build -mod=readonly -v ./...
go test -mod=readonly -race -count=1 ./...
```

The latest runner labels intentionally follow GitHub's platform upgrades to
catch compatibility issues on newer systems while continuing to use Go 1.20.
These native checks cover platform-specific filesystem and SQLite behavior.

# License

FolderChecksum is licensed under the [MIT License](LICENSE).
Third-party components retain their own licenses; see
[THIRD_PARTY_NOTICES.txt](THIRD_PARTY_NOTICES.txt) for their notices.
Review and update those notices when changing dependencies or release toolchains.
