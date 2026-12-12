package main

import (
	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
)

func main() {
	// Create an instance of the app structure
	app := NewApp()
	defer app.recoverPanic("main")
	width := 1024
	height := 768
	if app.preferences.WindowWidth > 0 {
		width = app.preferences.WindowWidth
	}
	if app.preferences.WindowHeight > 0 {
		height = app.preferences.WindowHeight
	}

	// Create application with options
	err := wails.Run(&options.App{
		Title:  "tbl",
		Width:  width,
		Height: height,
		Menu:   app.applicationMenu(),
		AssetServer: &assetserver.Options{
			Assets: assets,
		},
		DragAndDrop: &options.DragAndDrop{
			EnableFileDrop:     true,
			DisableWebViewDrop: true,
		},
		BackgroundColour: &options.RGBA{R: 27, G: 38, B: 54, A: 1},
		OnStartup:        app.startup,
		OnBeforeClose:    app.beforeClose,
		Bind: []interface{}{
			app,
		},
	})

	if err != nil {
		app.logError("main.run", err, "")
		println("Error:", err.Error())
	}
}
