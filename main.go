package main

import (
	"embed"
	"log"

	"github.com/wailsapp/wails/v3/pkg/application"

	"thebigs2editor/internal/services"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	editorService := services.NewEditorService()
	assetHandler := application.AssetFileServerFS(assets)
	app := application.New(application.Options{
		Name:        "TheBigs2Editor",
		Description: "Editor de The Bigs 2 — jogadores, times, uniformes, elencos, telas e vídeos",
		Services: []application.Service{
			application.NewService(editorService),
		},
		Assets: application.AssetOptions{
			Handler: services.WrapAssetsHandler(editorService, assetHandler),
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
	})

	app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:            "The Bigs 2 - Editor (Go + Wails)",
		Width:            1440,
		Height:           900,
		MinWidth:         1120,
		MinHeight:        700,
		BackgroundColour: application.NewRGB(11, 15, 25),
		URL:              "/",
	})

	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
