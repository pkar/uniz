# Installation and releases

## Install a release

Each tagged release on [GitHub](https://github.com/pkar/uniz/releases) ships `uniz-linux-amd64`, `uniz-linux-arm64`, `uniz-darwin-arm64`, and `uniz-darwin-amd64` along with a `checksums.txt` of their SHA-256 sums. `install.sh` downloads the binary for your platform from the latest release, checks it against that release's `checksums.txt`, and installs it into `~/.local/bin` (set `UNIZ_INSTALL_DIR` to change this). If there is no prebuilt binary for your platform and Go is installed, it builds the same tag from source. It needs `curl`, not sudo. The checksums catch corrupted downloads, but they aren't a signature: they come from the same place as the binaries.

```sh
curl -fsSL -o install.sh https://raw.githubusercontent.com/pkar/uniz/main/install.sh
less install.sh
sh install.sh
```

Or use the Go toolchain: `go install github.com/pkar/uniz/cmd/uniz@latest` (this sets `uniz --version` to `dev`).

To cut a release, push a `v*` tag, e.g. `git tag v0.1.0 && git push origin v0.1.0`. The release workflow runs the tests on Linux and macOS, cross-builds the four binaries with `CGO_ENABLED=0`, and publishes them with generated notes.

## Build and run

Requires Go 1.26 or newer.

```sh
make build
./bin/uniz ls
./bin/uniz ls -al .
./bin/uniz ls -lRS --si internal
./bin/uniz ls -- -filename
make install                     # installs to ~/.local/bin
make install BINDIR=/your/bin    # choose a different directory
```

Add the installation directory to your `PATH`. `PREFIX` selects `PREFIX/bin`; `BINDIR` takes precedence. `DESTDIR` supports staged installation. Use `make build VERSION=0.1.0` to set `uniz --version` (defaults to `git describe --tags --always --dirty`, or `dev` if unavailable). Run `make` for target help and `make check` for formatting checks, vet, and tests.
