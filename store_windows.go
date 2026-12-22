//go:build windows

package main

func dataDir(exeDir string) (string, error) {
	return exeDir, nil
}
