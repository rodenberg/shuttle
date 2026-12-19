package app

import (
	"runtime"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// Version is the version of the application, set at build time.
var Version = "0.1.0"

// ApplicationService gives the frontend what belongs to the window and the
// application itself: version, file choosers, quitting.
type ApplicationService struct {
	services *services
}

// About describes the application.
type About struct {
	Version       string `json:"version"`
	Platform      string `json:"platform"`
	DataDirectory string `json:"dataDirectory"`
}

// About returns the version and where the data lives.
func (service *ApplicationService) About() About {
	return About{Version: Version, Platform: runtime.GOOS, DataDirectory: service.services.paths.Root}
}

// ChooseFiles asks for local files to upload.
func (service *ApplicationService) ChooseFiles(title string, directory string, folders bool) ([]string, error) {
	dialog := application.Get().Dialog.OpenFile().
		SetTitle(title).
		CanChooseFiles(!folders).
		CanChooseDirectories(folders).
		CanCreateDirectories(folders).
		ShowHiddenFiles(true)
	if directory != "" {
		dialog = dialog.SetDirectory(directory)
	}
	if service.services.mainWindow != nil {
		dialog = dialog.AttachToWindow(service.services.mainWindow)
	}
	paths, err := dialog.PromptForMultipleSelection()
	if paths == nil {
		paths = []string{}
	}
	return paths, err
}

// ChooseFile asks for one local file, such as a key file or an editor.
func (service *ApplicationService) ChooseFile(title string, directory string) (string, error) {
	dialog := application.Get().Dialog.OpenFile().SetTitle(title).CanChooseFiles(true).ShowHiddenFiles(true)
	if directory != "" {
		dialog = dialog.SetDirectory(directory)
	}
	if service.services.mainWindow != nil {
		dialog = dialog.AttachToWindow(service.services.mainWindow)
	}
	return dialog.PromptForSingleSelection()
}

// ChooseSaveFile asks where to save a file, such as an export.
func (service *ApplicationService) ChooseSaveFile(title string, name string) (string, error) {
	dialog := application.Get().Dialog.SaveFile().SetFilename(name)
	if service.services.mainWindow != nil {
		dialog = dialog.AttachToWindow(service.services.mainWindow)
	}
	_ = title
	return dialog.PromptForSingleSelection()
}

// SetWindowFocused tells whether the window is in front, for the system
// notifications.
func (service *ApplicationService) SetWindowFocused(focused bool) {
	service.services.Notifications.SetWindowFocused(focused)
}

// Quit closes the application.
func (service *ApplicationService) Quit() {
	application.Get().Quit()
}
