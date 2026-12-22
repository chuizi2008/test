//go:build darwin

package main

import (
	"errors"
	"os"
)

func osWriteShot(path string, buf []byte) error {
	return os.WriteFile(path, buf, 0o600)
}

// captureOutsideProcess captures in-process on macOS. The Windows black-frame
// workaround is not needed here, and ScreenCaptureKit permission belongs to
// this app bundle.
func captureOutsideProcess() ([]byte, error) {
	buf, err := capturePNG()
	if err != nil {
		return nil, errors.New("截图失败。请在“系统设置 → 隐私与安全性 → 屏幕录制”里允许 Octopus，然后退出并重新打开")
	}
	return buf, nil
}
