package ftp

import (
	"context"
	"strings"

	ftplibrary "github.com/jlaffaye/ftp"

	"shuttle/src/domain"
	"shuttle/src/features/remote"
	"shuttle/src/shared/failures"
)

// maximumLinkProbes bounds how many links of one listing are checked for
// being folders, which costs two commands each.
const maximumLinkProbes = 50

// unknownFreeSpace tells FTP does not report free space.
const unknownFreeSpace = -1

// List returns the whole folder in one page.
func (fileSystem *FileSystem) List(ctx context.Context, path string, _ string) (domain.Listing, error) {
	if err := fileSystem.acquire(ctx); err != nil {
		return domain.Listing{}, err
	}
	defer fileSystem.release()
	return fileSystem.listLocked(path)
}

func (fileSystem *FileSystem) listLocked(path string) (domain.Listing, error) {
	folder := remote.Clean(path)
	// Without MLSD, "LIST -a" makes most servers include the dot files.
	argument := fileSystem.serverPath(folder)
	if !fileSystem.preciseTimes {
		argument = "-a " + argument
	}
	fileSystem.logger.startCapture()
	entries, err := fileSystem.connection.List(argument)
	rawLines := fileSystem.logger.stopCapture()
	if err != nil {
		return domain.Listing{}, mapError(err, folder, operationRead)
	}
	details := parseDetails(rawLines)
	listing := domain.Listing{Path: folder, Entries: []domain.Entry{}, FreeSpace: unknownFreeSpace}
	probes := 0
	for _, libraryEntry := range entries {
		if libraryEntry.Name == "." || libraryEntry.Name == ".." || libraryEntry.Name == "" {
			continue
		}
		entry := fileSystem.convert(folder, libraryEntry, details[libraryEntry.Name])
		if entry.Kind == domain.EntryLink && probes < maximumLinkProbes {
			probes++
			entry.LinkToFolder = fileSystem.isFolderLocked(entry.Path)
		}
		listing.Entries = append(listing.Entries, entry)
	}
	return listing, nil
}

// convert turns an entry of the library, completed with what the raw line
// said, into a domain entry.
func (fileSystem *FileSystem) convert(folder string, libraryEntry *ftplibrary.Entry, detail lineDetails) domain.Entry {
	name := fileSystem.encoding.fromServer(libraryEntry.Name)
	entry := domain.Entry{
		Name:        name,
		Path:        remote.Join(folder, name),
		Kind:        domain.EntryFile,
		Size:        int64(libraryEntry.Size),
		ModifiedAt:  libraryEntry.Time,
		Permissions: detail.permissions,
		Owner:       detail.owner,
		Group:       detail.group,
		Hidden:      strings.HasPrefix(name, "."),
	}
	switch {
	case libraryEntry.Type == ftplibrary.EntryTypeFolder:
		entry.Kind = domain.EntryFolder
		entry.Size = 0
	case libraryEntry.Type == ftplibrary.EntryTypeLink || detail.link:
		entry.Kind = domain.EntryLink
		entry.LinkTarget = fileSystem.encoding.fromServer(libraryEntry.Target)
		if detail.linkTarget != "" {
			entry.LinkTarget = fileSystem.encoding.fromServer(detail.linkTarget)
		}
	}
	return entry
}

// isFolderLocked tells whether a path can be entered, by changing to it.
func (fileSystem *FileSystem) isFolderLocked(path string) bool {
	return fileSystem.connection.ChangeDir(fileSystem.serverPath(path)) == nil
}

// Stat describes one entry, with MLST when the server has it, else from the
// listing of its folder.
func (fileSystem *FileSystem) Stat(ctx context.Context, path string) (domain.Entry, error) {
	if err := fileSystem.acquire(ctx); err != nil {
		return domain.Entry{}, err
	}
	defer fileSystem.release()
	return fileSystem.statLocked(path)
}

func (fileSystem *FileSystem) statLocked(path string) (domain.Entry, error) {
	cleaned := remote.Clean(path)
	if cleaned == "/" {
		return domain.Entry{Name: "", Path: "/", Kind: domain.EntryFolder}, nil
	}
	if fileSystem.preciseTimes {
		libraryEntry, err := fileSystem.connection.GetEntry(fileSystem.serverPath(cleaned))
		if err == nil {
			libraryEntry.Name = fileSystem.encoding.toServer(remote.Base(cleaned))
			return fileSystem.convert(remote.Parent(cleaned), libraryEntry, lineDetails{}), nil
		}
		if reply, isReply := replyOf(err); isReply && reply.Code == replyFileUnavailable {
			return domain.Entry{}, mapError(err, cleaned, operationRead)
		}
	}
	listing, err := fileSystem.listLocked(remote.Parent(cleaned))
	if err != nil {
		return domain.Entry{}, err
	}
	for _, entry := range listing.Entries {
		if entry.Name == remote.Base(cleaned) {
			return entry, nil
		}
	}
	return domain.Entry{}, failures.New(failures.KindNotFound, cleaned+" does not exist")
}
