// Package app owns the application lifecycle: it creates the Wails
// application, wires the feature services and opens the main window. It holds
// no business logic.
package app

import (
	"embed"
	"net/http"
	"runtime"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"shuttle/src/features/windowchrome"
	"shuttle/src/shared/runtimeguard"
)

const (
	applicationName        = "Shuttle"
	applicationDescription = "A simple file transfer client for SFTP, FTP and S3"

	mainWindowTitle     = "Shuttle"
	mainWindowWidth     = 1440
	mainWindowHeight    = 900
	mainWindowMinWidth  = 960
	mainWindowMinHeight = 600
)

// Run creates the Wails application and blocks until the last window is
// closed.
func Run(frontendAssets embed.FS) error {
	featureServices, err := newServices()
	if err != nil {
		return err
	}
	defer featureServices.shutdown()

	instance := application.New(application.Options{
		Name:           applicationName,
		Description:    applicationDescription,
		SingleInstance: singleInstance(featureServices),
		Services: []application.Service{
			application.NewService(&lifecycle{services: featureServices}),
			application.NewService(featureServices.Connections),
			application.NewService(featureServices.Importers),
			application.NewService(featureServices.Sessions),
			application.NewService(featureServices.Transfers),
			application.NewService(featureServices.Prompts),
			application.NewService(featureServices.Bookmarks),
			application.NewService(featureServices.Editing),
			application.NewService(featureServices.Compare),
			application.NewService(featureServices.Notifications),
			application.NewService(featureServices.Themes),
			application.NewService(featureServices.WindowChrome),
			application.NewService(featureServices.DragOut),
			application.NewService(featureServices.Application),
		},
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(frontendAssets),
			Middleware: func(next http.Handler) http.Handler {
				return runtimeguard.Middleware(next)
			},
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
	})

	windowOptions := application.WebviewWindowOptions{
		Title:            mainWindowTitle,
		Width:            mainWindowWidth,
		Height:           mainWindowHeight,
		MinWidth:         mainWindowMinWidth,
		MinHeight:        mainWindowMinHeight,
		BackgroundColour: application.NewRGB(22, 24, 29),
		Frameless:        runtime.GOOS == "windows",
		Mac: application.MacWindow{
			Backdrop: application.MacBackdropTranslucent,
			TitleBar: application.MacTitleBarHiddenInsetUnified,
		},
		URL:            "/",
		EnableFileDrop: true,
	}

	forwardEventsToFrontend(featureServices.bus, instance)
	window := instance.Window.NewWithOptions(windowOptions)
	featureServices.mainWindow = window
	window.OnWindowEvent(events.Common.WindowRuntimeReady, func(*application.WindowEvent) {
		windowchrome.LockToolbar(window.NativeWindow())
	})
	window.OnWindowEvent(events.Common.WindowFocus, func(*application.WindowEvent) {
		featureServices.Notifications.SetWindowFocused(true)
	})
	window.OnWindowEvent(events.Common.WindowLostFocus, func(*application.WindowEvent) {
		featureServices.Notifications.SetWindowFocused(false)
	})
	showWindowWhenNotificationOpens(featureServices.bus, window)
	forwardDroppedFiles(featureServices.bus, window)

	return instance.Run()
}
