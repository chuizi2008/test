//go:build windows

package main

import (
	_ "embed"
	"runtime"

	"github.com/getlantern/systray"
	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

//go:embed build/windows/icon.ico
var trayIcon []byte

func startTray(a *App) {
	runtime.LockOSThread()
	systray.Run(func() {
		systray.SetIcon(trayIcon)
		systray.SetTooltip("Octopus")
		show := systray.AddMenuItem("显示", "显示主窗口")
		hide := systray.AddMenuItem("隐藏", "隐藏到托盘")
		quit := systray.AddMenuItem("退出", "退出 Octopus")
		go func() {
			for {
				select {
				case <-show.ClickedCh:
					a.showWindow()
				case <-hide.ClickedCh:
					a.hideWindow()
				case <-quit.ClickedCh:
					if a.ctx != nil {
						wailsruntime.Quit(a.ctx)
					}
					systray.Quit()
					return
				}
			}
		}()
	}, func() {})
}
