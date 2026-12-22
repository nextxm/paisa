package main

import (
	"context"
	_ "embed"
	"os"

	"github.com/ananthakumaran/paisa/cmd"
	"github.com/ananthakumaran/paisa/desktop/logger"
	"github.com/ananthakumaran/paisa/internal/model/migration"
	"github.com/ananthakumaran/paisa/internal/server"
	"github.com/ananthakumaran/paisa/internal/service"
	"github.com/ananthakumaran/paisa/internal/utils"
	"github.com/shopspring/decimal"
	log "github.com/sirupsen/logrus"
	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/linux"
	"github.com/wailsapp/wails/v2/pkg/options/mac"
)

//go:embed build/appicon.png
var icon []byte

func main() {
	decimal.MarshalJSONWithoutQuotes = true
	// https://github.com/wailsapp/wails/issues/2977
	linuxGpuPolicy := linux.WebviewGpuPolicyNever

	if gpuPolicyConfig := os.Getenv("PAISA_GPU_POLICY"); gpuPolicyConfig != "" {
		if gpuPolicyConfig == "always" {
			linuxGpuPolicy = linux.WebviewGpuPolicyAlways
		} else if gpuPolicyConfig == "never" {
			linuxGpuPolicy = linux.WebviewGpuPolicyNever
		} else if gpuPolicyConfig == "ondemand" {
			linuxGpuPolicy = linux.WebviewGpuPolicyOnDemand
		} else {
			log.Warnf("Unknown gpuPolicy: %s", gpuPolicyConfig)
		}
	}

	var app *App
	hook := &logger.Hook{
		LogLevels: []log.Level{
			log.PanicLevel,
			log.FatalLevel,
		},
	}

	cmd.InitLogger(true, hook)
	cmd.InitConfig()

	db, err := utils.OpenDB()
	if err != nil {
		log.Fatal(err)
	}
	if err := migration.RunMigrations(db); err != nil {
		log.Fatal(err)
	}
	service.WarmCache(db)

	app = NewApp(db)
	hook.Ctx = &app.ctx

	bgCtx, cancelBg := context.WithCancel(context.Background())
	defer cancelBg()

	err = wails.Run(&options.App{
		Title: "Paisa",
		AssetServer: &assetserver.Options{
			Handler: server.BuildDesktop(bgCtx, db),
		},
		BackgroundColour: &options.RGBA{R: 250, G: 250, B: 250, A: 1},
		OnStartup:        app.startup,
		Bind: []interface{}{
			app,
		},
		WindowStartState:         options.Maximised,
		EnableDefaultContextMenu: true,
		Logger:                   &logger.Logger{},
		Mac: &mac.Options{
			About: &mac.AboutInfo{
				Title:   "Paisa",
				Message: "Version 0.7.4 \nForked from ananthakumaran/paisa\nMaintained at nextxm/paisa\nLicense: GNU AGPL-3.0-or-later",
				Icon:    icon,
			},
		},

		Linux: &linux.Options{
			Icon:             icon,
			ProgramName:      "Paisa",
			WebviewGpuPolicy: linuxGpuPolicy,
		},
	})

	if err != nil {
		log.Error("Error starting desktop app: ", err)
		println("Error:", err.Error())
	}
}
