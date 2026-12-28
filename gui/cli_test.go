package main

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestLocateCLIPrefersBundledExecutable(t *testing.T) {
	name := "clash-speedtest"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	dir := t.TempDir()
	sibling := filepath.Join(dir, name)
	if err := os.WriteFile(sibling, []byte("bundled cli"), 0o755); err != nil {
		t.Fatal(err)
	}

	pathLookedUp := false
	got := locateCLI(filepath.Join(dir, "clash-speedtest-gui"), func(string) (string, error) {
		pathLookedUp = true
		return filepath.Join("somewhere", name), nil
	})
	if got != sibling {
		t.Fatalf("locateCLI() = %q, want bundled sibling %q", got, sibling)
	}
	if pathLookedUp {
		t.Fatal("PATH was consulted even though the bundled CLI exists")
	}
}

func TestLocateCLIFallsBackToPath(t *testing.T) {
	dir := t.TempDir()
	fromPath := filepath.Join("installed", "clash-speedtest")
	got := locateCLI(filepath.Join(dir, "clash-speedtest-gui"), func(name string) (string, error) {
		if name != "clash-speedtest" && name != "clash-speedtest.exe" {
			t.Fatalf("looked up unexpected executable %q", name)
		}
		return fromPath, nil
	})
	if got != fromPath {
		t.Fatalf("locateCLI() = %q, want PATH fallback %q", got, fromPath)
	}
}

func TestLocateCLIIgnoresDirectoryWithCLIName(t *testing.T) {
	dir := t.TempDir()
	name := "clash-speedtest"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	if err := os.Mkdir(filepath.Join(dir, name), 0o755); err != nil {
		t.Fatal(err)
	}
	got := locateCLI(filepath.Join(dir, "clash-speedtest-gui"), func(string) (string, error) {
		return "", errors.New("not on PATH")
	})
	if got != "" {
		t.Fatalf("locateCLI() = %q, want empty when only a directory matches", got)
	}
}
