//go:build windows

package main

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
)

func osWriteShot(path string, buf []byte) error {
	return os.WriteFile(path, buf, 0o600)
}

// captureOutsideProcess grabs the desktop from a short-lived process.
// BitBlt inside the WebView2 process often returns a black frame, and a
// full-screen PNG is too large to push back through the page bridge.
func captureOutsideProcess() ([]byte, error) {
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	out := filepath.Join(os.TempDir(), "octopus-shot.png")
	cmd := exec.Command(exe, "--capture", out)
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: 0x08000000,
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = "截图失败"
		}
		return nil, errors.New(msg)
	}
	defer os.Remove(out)
	return os.ReadFile(out)
}
