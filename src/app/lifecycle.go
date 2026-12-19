package app

import (
	"context"

	"github.com/wailsapp/wails/v3/pkg/application"

	"shuttle/src/domain"
	"shuttle/src/shared/eventbus"
)

// lifecycle starts the background components once Wails runs and stops them
// when it quits. It exposes no method to the frontend.
type lifecycle struct {
	services *services
}

// ServiceStartup is called by Wails when the application starts.
func (component *lifecycle) ServiceStartup(ctx context.Context, _ application.ServiceOptions) error {
	return component.services.start(ctx)
}

// ServiceShutdown is called by Wails when the application quits.
func (component *lifecycle) ServiceShutdown() error {
	component.services.shutdown()
	return nil
}

// showWindowWhenNotificationOpens brings the window forward when the user
// clicks a notification; the frontend selects the session.
func showWindowWhenNotificationOpens(bus *eventbus.Bus, window *application.WebviewWindow) {
	bus.Subscribe(domain.EventNotificationOpened, func(eventbus.Event) {
		window.Show()
		window.Focus()
	})
}

// forwardEventsToFrontend emits every event of the bus to the frontend under
// the same name.
func forwardEventsToFrontend(bus *eventbus.Bus, instance *application.App) {
	bus.SubscribeAll(func(event eventbus.Event) {
		instance.Event.Emit(event.Name, event.Payload)
	})
}
