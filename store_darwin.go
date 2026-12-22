//go:build darwin

package main

import (
	"os"
	"path/filepath"
	"strings"
)

// dataDir keeps config beside the .app when that folder is writable.
// macOS may launch a downloaded app from a read-only translocated path, and
// /Applications is often not writable, so fall back to Application Support.
func dataDir(exeDir string) (string, error) {
	dir := exeDir
	if filepath.Base(exeDir) == "MacOS" {
		contents := filepath.Dir(exeDir)
		bundle := filepath.Dir(contents)
		if filepath.Base(contents) == "Contents" && strings.HasSuffix(bundle, ".app") {
			dir = filepath.Dir(bundle)
		}
	}
	if writableDir(dir) {
		return dir, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	fallback := filepath.Join(home, "Library", "Application Support", "Octopus")
	if err := os.MkdirAll(fallback, 0o755); err != nil {
		return "", err
	}
	return fallback, nil
}

func writableDir(dir string) bool {
	f, err := os.CreateTemp(dir, ".octopus-write-*")
	if err != nil {
		return false
	}
	name := f.Name()
	_ = f.Close()
	_ = os.Remove(name)
	return true
}
