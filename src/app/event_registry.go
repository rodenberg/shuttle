package app

import (
	"github.com/wailsapp/wails/v3/pkg/application"

	"shuttle/src/domain"
)

// Registering the events lets the binding generator emit their TypeScript
// types and lets Wails check the payload of every emitted event.
func init() {
	application.RegisterEvent[domain.ConnectionsChangedEvent](domain.EventConnectionsChanged)
	application.RegisterEvent[domain.Session](domain.EventSessionChanged)
	application.RegisterEvent[domain.SessionClosedEvent](domain.EventSessionClosed)
	application.RegisterEvent[domain.ListingChangedEvent](domain.EventListingChanged)
	application.RegisterEvent[domain.Prompt](domain.EventPromptRequested)
	application.RegisterEvent[domain.PromptResolvedEvent](domain.EventPromptResolved)
	application.RegisterEvent[domain.TransfersProgressEvent](domain.EventTransfersProgress)
	application.RegisterEvent[domain.Transfer](domain.EventTransferChanged)
	application.RegisterEvent[domain.TransferSummary](domain.EventTransfersSummary)
	application.RegisterEvent[domain.BatchFinishedEvent](domain.EventBatchFinished)
	application.RegisterEvent[domain.EditsChangedEvent](domain.EventEditsChanged)
	application.RegisterEvent[domain.OperationProgressEvent](domain.EventOperationProgress)
	application.RegisterEvent[domain.ThemesChangedEvent](domain.EventThemesChanged)
	application.RegisterEvent[domain.NotificationsChangedEvent](domain.EventNotificationsChanged)
	application.RegisterEvent[domain.NotificationOpenedEvent](domain.EventNotificationOpened)
	application.RegisterEvent[domain.BookmarksChangedEvent](domain.EventBookmarksChanged)
	application.RegisterEvent[domain.HistoryChangedEvent](domain.EventHistoryChanged)
	application.RegisterEvent[domain.FilesDroppedEvent](domain.EventFilesDropped)
	application.RegisterEvent[domain.DragOutEvent](domain.EventDragOutMoved)
	application.RegisterEvent[domain.DragOutEvent](domain.EventDragOutEnded)
	application.RegisterEvent[domain.SessionLogEvent](domain.EventSessionLog)
}
