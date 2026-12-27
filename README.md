# uniz

Run 118 Unix-style commands from one binary or import `github.com/pkar/uniz`
to run them in Go. Both use only the Go standard library.

## Install and run

With Go 1.26 or newer:

```sh
go install github.com/pkar/uniz/cmd/uniz@latest
uniz ls -al .
uniz --help
uniz ls --help
```

For Linux and macOS, you can also [install a prebuilt binary](docs/install.md).

## Guides

| Guide | Covers |
| --- | --- |
| [Commands](COMMANDS.md) | All commands and differences from GNU and BSD tools |
| [Command examples](docs/cli.md) | Flags, pipelines and file safety |
| [Files and processes](docs/advanced.md) | Follow logs, find files and run jobs in parallel |
| [Comparison and inspection](docs/inspect.md) | Compare files, edit streams and inspect binaries |
| [Archives](docs/archives.md) | Compression, extraction and overwrite rules |
| [Data and networking](docs/extras.md) | JSON, CSV, DNS and HTTP |
| [Go library](docs/library.md) | Run commands and call typed functions |
| [Runner](docs/runner.md) | In-process pipelines, permissions and limits |
| [Installation and releases](docs/install.md) | Download, build and install uniz |
