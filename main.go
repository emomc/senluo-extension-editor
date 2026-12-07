package main

import (
	"embed"
	"io/fs"
	"log"

	"github.com/wailsapp/wails/v3/pkg/application"
	"senluo.local/editor/internal/desktop"
)

const appName = desktop.AppName

//go:embed frontend/dist
var assets embed.FS

func main() {
	if activateRunningWindow() {
		return
	}

	webAssets, err := fs.Sub(assets, "frontend/dist")
	if err != nil {
		log.Fatal(err)
	}
	launcher, err := desktop.NewLauncher()
	if err != nil {
		log.Fatal(err)
	}

	app := application.New(application.Options{
		Name:        appName,
		Description: "森罗物语扩展项目工作区",
		Assets: application.AssetOptions{
			Handler: application.BundledAssetFileServer(webAssets),
		},
		Services: []application.Service{application.NewService(launcher)},
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID: "senluo.editor.launcher",
			OnSecondInstanceLaunch: func(application.SecondInstanceData) {
				application.InvokeAsync(func() { showLauncher(application.Get()) })
			},
		},
	})
	showLauncher(app)
	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}

func showLauncher(app *application.App) {
	if window, found := app.Window.GetByName(desktop.WindowName); found {
		window.Show()
		window.UnMinimise()
		window.Focus()
		return
	}
	window := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:                       desktop.WindowName,
		Title:                      appName,
		Width:                      1000,
		Height:                     630,
		MinWidth:                   740,
		MinHeight:                  490,
		BackgroundColour:           application.NewRGB(255, 255, 255),
		DefaultContextMenuDisabled: true,
		Windows:                    application.WindowsWindow{Theme: application.Light},
	})
	window.Center()
	window.Show()
}
