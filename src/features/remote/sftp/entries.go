package sftp

import (
	"os"
	"strconv"
	"strings"

	"github.com/pkg/sftp"

	"shuttle/src/domain"
)

// entryOf describes a listed file, folder or link. A link is described with
// its target, so a link to a folder can be entered.
func (fileSystem *fileSystem) entryOf(path string, information os.FileInfo) domain.Entry {
	name := information.Name()
	entry := domain.Entry{
		Name:        name,
		Path:        path,
		Kind:        domain.EntryFile,
		Size:        information.Size(),
		ModifiedAt:  information.ModTime(),
		Permissions: permissionsText(information.Mode()),
		Hidden:      strings.HasPrefix(name, "."),
	}
	if stat, ok := information.Sys().(*sftp.FileStat); ok {
		entry.Owner = strconv.FormatUint(uint64(stat.UID), 10)
		entry.Group = strconv.FormatUint(uint64(stat.GID), 10)
	}
	switch {
	case information.IsDir():
		entry.Kind = domain.EntryFolder
		entry.Size = 0
	case information.Mode()&os.ModeSymlink != 0:
		entry.Kind = domain.EntryLink
		if target, err := fileSystem.client.ReadLink(path); err == nil {
			entry.LinkTarget = target
		}
		if target, err := fileSystem.client.Stat(path); err == nil {
			entry.LinkToFolder = target.IsDir()
			if !target.IsDir() {
				entry.Size = target.Size()
			}
		}
	}
	return entry
}

// permissionsText writes a mode as ls does: "drwxr-xr-x", "lrwxrwxrwx".
func permissionsText(mode os.FileMode) string {
	kind := "-"
	switch {
	case mode.IsDir():
		kind = "d"
	case mode&os.ModeSymlink != 0:
		kind = "l"
	}
	return kind + mode.Perm().String()[1:]
}

// formatMode writes a mode in octal, as chmod takes it.
func formatMode(mode uint32) string {
	return strconv.FormatUint(uint64(mode), 8)
}

func itoa(value int) string { return strconv.Itoa(value) }

func itoa64(value int64) string { return strconv.FormatInt(value, 10) }
