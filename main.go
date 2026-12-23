package main

import (
	"context"
	"embed"
	"fmt"
	"os"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/linux"
	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"

	"github.com/ashokhin/go-countdown/internal/app"
)

//go:embed all:frontend/dist
var assets embed.FS

// appIconPNG is used for the window/taskbar icon on Linux (see
// options.Linux.Icon below). Windows instead gets its icon compiled into the
// .exe itself from build/windows/icon.ico, and doesn't need this.
//
//go:embed assets/icon.png
var appIconPNG []byte

func main() {
	backend := app.New()
	var appCtx context.Context
	prefs := app.LoadPrefs()
	startState := options.Normal
	if prefs.Maximised {
		startState = options.Maximised
	}

	err := wails.Run(&options.App{
		Title:            "Countdown Timers",
		Width:            prefs.WindowWidth,
		Height:           prefs.WindowHeight,
		MinWidth:         app.MinWindowWidth,
		MinHeight:        app.MinWindowHeight,
		WindowStartState: startState,
		AssetServer: &assetserver.Options{
			Assets: assets,
		},
		BackgroundColour: &options.RGBA{R: 27, G: 38, B: 54, A: 1},
		OnStartup: func(ctx context.Context) {
			appCtx = ctx
			backend.Startup(ctx)
		},
		SingleInstanceLock: &options.SingleInstanceLock{
			UniqueId: "com.ashokhin.go-countdown",
			OnSecondInstanceLaunch: func(options.SecondInstanceData) {
				if appCtx == nil {
					return
				}
				wailsruntime.WindowUnminimise(appCtx)
				wailsruntime.Show(appCtx)
				wailsruntime.WindowSetAlwaysOnTop(appCtx, true)
				wailsruntime.WindowSetAlwaysOnTop(appCtx, false)
			},
		},
		OnBeforeClose: func(ctx context.Context) bool {
			next := prefs
			switch {
			case wailsruntime.WindowIsMinimised(ctx):
				// The reported size is meaningless while minimised: keep
				// the last saved one.
			case wailsruntime.WindowIsMaximised(ctx):
				// Keep the last normal size, to restore to on un-maximise.
				next.Maximised = true
			default:
				next.WindowWidth, next.WindowHeight = wailsruntime.WindowGetSize(ctx)
				next.Maximised = false
			}
			if err := app.SavePrefs(next); err != nil {
				wailsruntime.LogWarningf(ctx, "saving window preferences: %v", err)
			}
			return false // false = allow the window to actually close
		},
		Linux: &linux.Options{
			Icon: appIconPNG,
		},
		Bind: []interface{}{
			backend,
		},
	})

	if err != nil {
		fmt.Fprintln(os.Stderr, "Error:", err)
		os.Exit(1)
	}
}
