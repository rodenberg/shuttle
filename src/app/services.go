package app

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"os"
	"sync"
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/application"

	"shuttle/src/domain"
	"shuttle/src/features/bookmarks"
	"shuttle/src/features/compare"
	"shuttle/src/features/connections"
	"shuttle/src/features/dragout"
	"shuttle/src/features/editing"
	"shuttle/src/features/importers"
	"shuttle/src/features/notifications"
	"shuttle/src/features/prompts"
	"shuttle/src/features/sessions"
	"shuttle/src/features/settings"
	"shuttle/src/features/themes"
	"shuttle/src/features/transfers"
	"shuttle/src/features/windowchrome"
	"shuttle/src/shared/applicationpaths"
	"shuttle/src/shared/database"
	"shuttle/src/shared/eventbus"
	"shuttle/src/shared/power"
	"shuttle/src/shared/secrets"
)

// memorySecretsVariable keeps the secrets in memory instead of the
// Keychain, for a throwaway test profile.
const memorySecretsVariable = "SHUTTLE_MEMORY_SECRETS"

// services holds the feature services exposed to the frontend and the
// components they share. Dependencies are wired here so features never
// construct each other.
type services struct {
	shutdownOnce sync.Once
	paths        applicationpaths.Paths
	database     *sql.DB
	bus          *eventbus.Bus
	mainWindow   *application.WebviewWindow

	Connections   *connections.Service
	Importers     *importers.Service
	Sessions      *sessions.Service
	Transfers     *transfers.Service
	Prompts       *prompts.Service
	Bookmarks     *bookmarks.Service
	Editing       *editing.Service
	Compare       *compare.Service
	Notifications *notifications.Service
	Themes        *themes.Service
	WindowChrome  *windowchrome.Service
	DragOut       *dragout.Service
	Application   *ApplicationService
}

func newServices() (*services, error) {
	paths, err := applicationpaths.Resolve()
	if err != nil {
		return nil, err
	}
	connection, err := database.Open(paths.DatabaseFile())
	if err != nil {
		return nil, err
	}
	home, err := os.UserHomeDir()
	if err != nil {
		connection.Close()
		return nil, fmt.Errorf("locating the home folder: %w", err)
	}
	var secretStore secrets.Store = secrets.NewStore(paths.Root)
	if os.Getenv(memorySecretsVariable) != "" {
		secretStore = secrets.NewMemoryStore()
	}
	bus := eventbus.New()
	settingsStore := settings.NewRepository(connection)

	featureServices := &services{paths: paths, database: connection, bus: bus}
	featureServices.Notifications = notifications.NewService(connection, settingsStore, bus)
	featureServices.Prompts = prompts.NewService(bus)
	certificates := connections.NewCertificates(connection)
	featureServices.Connections = connections.NewService(connections.NewRepository(connection), certificates, secretStore, bus, home)
	featureServices.Sessions = sessions.NewService(sessions.Dependencies{
		Database:         connection,
		Connections:      connectionSource{connections: featureServices.Connections},
		Dialer:           protocolDialer(),
		Prompts:          featureServices.Prompts,
		Certificates:     certificates,
		Settings:         settingsStore,
		Publisher:        bus,
		Notifier:         featureServices.Notifications,
		Home:             home,
		StagingDirectory: paths.StagingDirectory(),
		LogsDirectory:    paths.LogsDirectory(),
		Secrets:          secretStore,
	})
	featureServices.Transfers = transfers.NewService(transfers.Dependencies{
		Database:  connection,
		Sessions:  transferSessions{sessions: featureServices.Sessions},
		Prompts:   featureServices.Prompts,
		Settings:  settingsStore,
		Publisher: bus,
		Notifier:  featureServices.Notifications,
		KeepAwake: keepAwake,
	})
	featureServices.Connections.UseTester(featureServices.Sessions)
	featureServices.Connections.UseDeletionListener(deletionListener{sessions: featureServices.Sessions, transfers: featureServices.Transfers})
	featureServices.Importers = importers.NewService(featureServices.Connections, home, bus)
	featureServices.Bookmarks = bookmarks.NewService(connection, bus)
	featureServices.Editing = editing.NewService(connection, settingsStore, bus, featureServices.Prompts,
		editingTransfers{sessions: featureServices.Sessions, transfers: featureServices.Transfers}, paths.EditsDirectory())
	featureServices.Compare = compare.NewService(comparePorts{sessions: featureServices.Sessions, transfers: featureServices.Transfers}, bus)
	featureServices.Themes = themes.NewService(themes.NewRegistry(paths.ThemesDirectory(), bus))
	featureServices.WindowChrome = windowchrome.NewService(featureServices.nativeWindow)
	featureServices.DragOut = dragout.NewService(dragout.Dependencies{
		Downloader:   dragDownloads{transfers: featureServices.Transfers},
		Publisher:    bus,
		NativeWindow: featureServices.nativeWindow,
	})
	featureServices.Application = &ApplicationService{services: featureServices}

	featureServices.Notifications.Subscribe(bus)
	bus.Subscribe(domain.EventSessionClosed, func(event eventbus.Event) {
		if closed, ok := event.Payload.(domain.SessionClosedEvent); ok {
			featureServices.Editing.StopSession(closed.SessionID)
			featureServices.Prompts.CancelSession(closed.SessionID)
		}
	})
	return featureServices, nil
}

func (featureServices *services) start(ctx context.Context) error {
	// Notifications are optional: a failure leaves the rest working.
	if err := featureServices.Notifications.Start(ctx); err != nil {
		slog.Warn("starting the notifications", "error", err)
	}
	if err := featureServices.Editing.Start(); err != nil {
		slog.Warn("starting the remote editing", "error", err)
	}
	return featureServices.Transfers.Start()
}

func (featureServices *services) shutdown() {
	featureServices.shutdownOnce.Do(featureServices.stop)
}

func (featureServices *services) stop() {
	featureServices.Transfers.Shutdown()
	featureServices.Sessions.Shutdown()
	featureServices.Editing.Shutdown()
	featureServices.Notifications.Stop()
	_ = featureServices.database.Close()
}

// nativeWindow returns the platform window once the application runs.
func (featureServices *services) nativeWindow() unsafe.Pointer {
	if featureServices.mainWindow == nil {
		return nil
	}
	return featureServices.mainWindow.NativeWindow()
}

func keepAwake() (func(), error) {
	release, err := power.KeepAwake()
	if err != nil {
		return nil, err
	}
	return func() { release() }, nil
}
