package main

import (
	"embed"
	"fmt"
	"net/http"
	"os"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	if len(os.Args) >= 3 && os.Args[1] == "--capture" {
		if err := captureToFile(os.Args[2]); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		os.Exit(0)
	}

	app := NewApp()

	err := wails.Run(&options.App{
		Title:             "Octopus",
		Width:             1040,
		Height:            720,
		MinWidth:          860,
		MinHeight:         560,
		HideWindowOnClose: true,
		BackgroundColour:  options.NewRGB(244, 246, 248),
		AssetServer: &assetserver.Options{
			Assets:     assets,
			Middleware: shotMiddleware(app),
		},
		OnStartup: app.startup,
		Bind: []interface{}{
			app,
		},
		DragAndDrop: &options.DragAndDrop{
			EnableFileDrop:     true,
			DisableWebViewDrop: true,
		},
		SingleInstanceLock: &options.SingleInstanceLock{
			UniqueId: "OctopusWailsClient",
			OnSecondInstanceLaunch: func(options.SecondInstanceData) {
				app.showWindow()
			},
		},
		Windows: &windows.Options{
			DisablePinchZoom: true,
			Theme:            windows.SystemDefault,
		},
	})
	if err != nil {
		println("Error:", err.Error())
	}
}

func shotMiddleware(app *App) assetserver.Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/shot.png" {
				next.ServeHTTP(w, r)
				return
			}
			app.mu.Lock()
			buf := app.shotPNG
			app.mu.Unlock()
			if len(buf) == 0 {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Content-Type", "image/png")
			w.Header().Set("Cache-Control", "no-store")
			_, _ = w.Write(buf)
		})
	}
}
