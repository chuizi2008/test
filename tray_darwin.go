//go:build darwin

package main

// startTray is a no-op on macOS. Wails v2 and getlantern/systray both define
// an AppDelegate and both need the main thread, so the Windows tray cannot be
// linked here. Closing the window hides the app; the Dock icon shows it again.
func startTray(_ *App) {}
