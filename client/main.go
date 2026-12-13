package main

import (
	"embed"
	"log"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"

	"github.com/ThiagoPffer/piffer-financas/client/internal/secrets"
	"github.com/ThiagoPffer/piffer-financas/client/internal/settings"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	dir, err := settings.DefaultDir()
	if err != nil {
		log.Fatal(err)
	}
	app := NewApp(&settings.Store{Dir: dir}, secrets.Keyring{})

	err = wails.Run(&options.App{
		Title:     "piffer finanças",
		Width:     1280,
		Height:    820,
		MinWidth:  960,
		MinHeight: 640,
		AssetServer: &assetserver.Options{
			Assets: assets,
		},
		BackgroundColour: &options.RGBA{R: 238, G: 241, B: 245, A: 1},
		OnStartup:        app.startup,
		Bind:             []interface{}{app},
	})
	if err != nil {
		log.Fatal(err)
	}
}
