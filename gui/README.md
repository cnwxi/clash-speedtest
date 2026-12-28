# Fyne GUI

This desktop app is a separate Fyne program in the same Go module. It starts the existing `clash-speedtest` CLI as a child process, reads its streaming TSV output, and displays results and logs. It does not embed a browser or duplicate the speed-test implementation.

## Build requirements

- Go 1.24 or newer
- macOS: Xcode Command Line Tools
- Linux (Debian/Ubuntu): `sudo apt install build-essential pkg-config libgl1-mesa-dev xorg-dev`
- Windows: Go and a MinGW-w64 GCC toolchain on `PATH` (MSYS2 UCRT64 is suitable)

Fyne's desktop driver uses cgo and OpenGL. Build on each target OS instead of cross-compiling the GUI from another OS.

## Run and build

From the repository root:

```sh
go run ./gui
go build -o clash-speedtest-gui ./gui
```

On Windows PowerShell:

```powershell
go run .\gui
go build -o clash-speedtest-gui.exe .\gui
```

The GUI first looks for `clash-speedtest` beside the GUI executable, then on `PATH`. It also has a file picker for choosing the CLI manually. The CLI is intentionally kept as a separate executable and is packaged beside the GUI in release archives.

## Automated release archives

Pushing a version tag runs `.github/workflows/release.yml`. GoReleaser publishes the CLI archives, then the GUI job builds on Linux, Windows and macOS and uploads a bundle containing both programs:

- `clash-speedtest-gui_<version>_linux_amd64.tar.gz`
- `clash-speedtest-gui_<version>_windows_amd64.tar.gz`
- `clash-speedtest-gui_<version>_darwin_universal.tar.gz`

The Linux and Windows archives contain `clash-speedtest` and `clash-speedtest-gui` side by side, so the GUI finds its matching CLI automatically. The macOS archive contains a universal (Intel and Apple Silicon) `Clash SpeedTest.app`; both executables live in `Contents/MacOS`. The app is ad-hoc signed by the workflow but is not notarized with an Apple Developer ID, so Gatekeeper may require the standard right-click → Open confirmation on first launch.

The same packages can be produced locally on the target OS:

```sh
bash scripts/package-gui-release.sh v1.2.3 dist
```

GitHub upload tokens are passed to the CLI as command-line arguments because that is the CLI's current interface. The GUI masks them in its fields, but operating-system process inspection may still expose them while a run is active.
