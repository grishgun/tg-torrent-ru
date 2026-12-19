# Build the ARM64 archive for RouterOS

[Project](../README.en.md) · [Русский](build.ru.md) · [Install with WinBox](routeros.en.md)

Use this guide to build the Telegram bot from source and check the archive before importing it into RouterOS. Transmission runs separately. The build needs neither Docker nor a live Telegram token.

## Build and verify

Use Linux or WSL 2 with Bash, Go 1.27.5, Python 3.11+ and `sha256sum`. The first run downloads the Go modules and a pinned archive containing public CA certificates. Run these commands in the repository root.

```bash
bash scripts/build.sh
(cd dist && sha256sum --check SHA256SUMS)
```

Look for `tg-ru4-ros.tar: OK`. Upload **dist/tg-ru4-ros.tar** directly to the router. Keep `dist/SHA256SUMS` to verify the transfer. Each successful build replaces these two files. Set `DIST_DIR` to use another directory.

[The build script](../scripts/build.sh) verifies the Go module cache, runs the test suite and `go vet`, and cross-compiles a static Linux ARM64 executable with embedded time zone data. It unsets the live integration-test endpoint. The optional integration test changes torrents and session settings, so only run it against a disposable Transmission instance.

[The packager](../pack/build_image.py) checks the ARM64 executable and builds a single compressed OCI layer. It validates the image configuration, content digests and unpacked filesystem before writing the result.

| Image property | Value |
|---|---|
| Local tag | `local/tg-torrent-ru:2.3.0-ru4-ros` |
| Platform | `linux/arm64/v8` |
| User and group | `1000:1000` |
| Entrypoint | `/transmission-telegram` |
| State | `/config/state.json` on a writable mount |

The image starts the executable directly. It has no shell or package manager. Use the RouterOS container log for diagnostics. Keep secrets in the runtime environment. The build packages the executable, public CA bundle, empty directories and license notices.

## Offline build

Prepare the Go module cache on the build machine with `(cd src && go mod download)` while online. Save the [Alpine 3.24.4 ARM64 minirootfs](https://dl-cdn.alpinelinux.org/alpine/v3.24/releases/aarch64/alpine-minirootfs-3.24.4-aarch64.tar.gz) outside the repository. Then use an absolute path to the archive.

```bash
ALPINE_ROOTFS="$HOME/Downloads/alpine-minirootfs-3.24.4-aarch64.tar.gz" GOPROXY=off bash scripts/build.sh
```

Both modes check the SHA-256 digests of the archive and the extracted certificate bundle. A mismatch stops the build. Check the source URL and file version before trying again. Only the PEM trust store is copied from that archive.

## Reproducibility and notices

To compare two builds, use the same source revision, Go toolchain, Python and zlib versions. The release was tested with Go 1.27.5, Python 3.12.16 and zlib 1.4 on Linux amd64. Different compression libraries can change the archive digest even with identical binaries. Verify a downloaded release against the checksum provided with that release.

[Third-party notices](../pack/licenses/NOTICE.txt) are also included under `/usr/share/licenses/tg-torrent-ru/`. The unmodified PEM data comes from [Alpine ca-certificates-bundle 20261020-r0](https://pkgs.alpinelinux.org/package/v3.24/main/aarch64/ca-certificates-bundle). See the [certificate sources](https://gitlab.alpinelinux.org/alpine/ca-certificates/-/archive/20261020/ca-certificates-20261020.tar.bz2) and the [pinned build recipe](https://gitlab.alpinelinux.org/alpine/aports/-/blob/e78f5987166c6ffbe23f6472e2e8f040298fe2da/main/ca-certificates/APKBUILD).
