package app

import (
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"shuttle/src/domain"
	"shuttle/src/shared/eventbus"
)

// Attributes the panes set on the elements files can be dropped on.
const (
	dropSessionAttribute = "data-drop-session"
	dropFolderAttribute  = "data-drop-folder"
	dropTargetAttribute  = "data-drop-target"
)

// forwardDroppedFiles tells the frontend which pane files from Finder were
// dropped on: the web view alone does not know their paths.
func forwardDroppedFiles(bus *eventbus.Bus, window *application.WebviewWindow) {
	window.OnWindowEvent(events.Common.WindowFilesDropped, func(event *application.WindowEvent) {
		target := event.Context().DropTargetDetails()
		if target == nil {
			return
		}
		sessionID := target.Attributes[dropSessionAttribute]
		if sessionID == "" {
			return
		}
		bus.Publish(domain.EventFilesDropped, domain.FilesDroppedEvent{
			SessionID: sessionID,
			Target:    target.Attributes[dropTargetAttribute],
			Folder:    target.Attributes[dropFolderAttribute],
			Paths:     event.Context().DroppedFiles(),
		})
	})
}
