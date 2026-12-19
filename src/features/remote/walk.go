package remote

import (
	"context"

	"shuttle/src/domain"
)

// ListAll reads every page of a folder.
func ListAll(ctx context.Context, fileSystem FileSystem, folder string) ([]domain.Entry, error) {
	entries := []domain.Entry{}
	token := ""
	for {
		listing, err := fileSystem.List(ctx, folder, token)
		if err != nil {
			return nil, err
		}
		entries = append(entries, listing.Entries...)
		if listing.NextToken == "" {
			return entries, nil
		}
		token = listing.NextToken
	}
}

// WalkFunc receives each entry under a folder; returning false skips the
// content of a folder.
type WalkFunc func(entry domain.Entry) (bool, error)

// Walk visits every entry under a folder, depth first, parents before their
// content. Links are reported, not followed.
func Walk(ctx context.Context, fileSystem FileSystem, folder string, visit WalkFunc) error {
	entries, err := ListAll(ctx, fileSystem, folder)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if err := ctx.Err(); err != nil {
			return err
		}
		descend, err := visit(entry)
		if err != nil {
			return err
		}
		if descend && entry.Kind == domain.EntryFolder {
			if err := Walk(ctx, fileSystem, entry.Path, visit); err != nil {
				return err
			}
		}
	}
	return nil
}

// RemoveAll deletes a file, or a folder with everything in it, reporting
// each deleted entry to progress when not nil.
func RemoveAll(ctx context.Context, fileSystem FileSystem, target string, isFolder bool, progress func(path string)) error {
	if isFolder {
		entries, err := ListAll(ctx, fileSystem, target)
		if err != nil {
			return err
		}
		for _, entry := range entries {
			if err := ctx.Err(); err != nil {
				return err
			}
			if err := RemoveAll(ctx, fileSystem, entry.Path, entry.Kind == domain.EntryFolder, progress); err != nil {
				return err
			}
		}
	}
	if err := fileSystem.Remove(ctx, target); err != nil {
		return err
	}
	if progress != nil {
		progress(target)
	}
	return nil
}

// Count returns the number of entries under a folder, the folder excluded,
// stopping at limit when limit is above zero.
func Count(ctx context.Context, fileSystem FileSystem, folder string, limit int) (int, error) {
	count := 0
	errLimit := context.Canceled
	err := Walk(ctx, fileSystem, folder, func(domain.Entry) (bool, error) {
		count++
		if limit > 0 && count >= limit {
			return false, errLimit
		}
		return true, nil
	})
	if err == errLimit {
		return count, nil
	}
	return count, err
}
