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

The GUI finds `clash-speedtest` on `PATH` or beside the GUI executable. It also has a file picker for choosing the CLI manually. The CLI is intentionally kept as a separate executable and must be installed or distributed beside the GUI.

GitHub upload tokens are passed to the CLI as command-line arguments because that is the CLI's current interface. The GUI masks them in its fields, but operating-system process inspection may still expose them while a run is active.
