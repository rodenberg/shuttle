package sessions

import (
	"context"
	"time"

	"shuttle/src/domain"
	"shuttle/src/features/remote"
	"shuttle/src/shared/failures"
)

// maximumShareLinkSeconds is the longest a Signature V4 link lasts: 7 days.
const maximumShareLinkSeconds = 7 * 24 * 60 * 60

func objectStore(fileSystem remote.FileSystem) (remote.ObjectStore, error) {
	store, isStore := fileSystem.(remote.ObjectStore)
	if !isStore {
		return nil, failures.New(failures.KindNotSupported, "Only S3 connections have object details")
	}
	return store, nil
}

// ObjectDetails returns what the inspector shows of an S3 object.
func (service *Service) ObjectDetails(sessionID string, path string) (domain.ObjectDetails, error) {
	ctx, cancel := context.WithTimeout(context.Background(), service.operationTimeout())
	defer cancel()
	var details domain.ObjectDetails
	err := service.run(ctx, sessionID, true, func(fileSystem remote.FileSystem) error {
		store, err := objectStore(fileSystem)
		if err != nil {
			return err
		}
		details, err = store.ObjectDetails(ctx, path)
		return err
	})
	return details, err
}

// SetMetadata changes the content type, cache control and user metadata of
// an object.
func (service *Service) SetMetadata(sessionID string, path string, metadata domain.ObjectMetadata) error {
	ctx, cancel := context.WithTimeout(context.Background(), service.operationTimeout())
	defer cancel()
	return service.run(ctx, sessionID, false, func(fileSystem remote.FileSystem) error {
		store, err := objectStore(fileSystem)
		if err != nil {
			return err
		}
		return store.SetMetadata(ctx, path, metadata)
	})
}

// SetStorageClass changes the storage class of objects.
func (service *Service) SetStorageClass(sessionID string, paths []string, storageClass string) error {
	ctx, cancel := context.WithTimeout(context.Background(), service.operationTimeout()*time.Duration(len(paths)+1))
	defer cancel()
	err := service.run(ctx, sessionID, false, func(fileSystem remote.FileSystem) error {
		store, err := objectStore(fileSystem)
		if err != nil {
			return err
		}
		for _, path := range paths {
			if err := store.SetStorageClass(ctx, path, storageClass); err != nil {
				return err
			}
		}
		return nil
	})
	if err == nil && len(paths) > 0 {
		service.changedFolder(sessionID, remote.Parent(paths[0]))
	}
	return err
}

// ShareLink makes a presigned link valid for the given seconds, at most 7
// days.
func (service *Service) ShareLink(sessionID string, path string, seconds int) (domain.ShareLink, error) {
	if seconds <= 0 || seconds > maximumShareLinkSeconds {
		return domain.ShareLink{}, failures.New(failures.KindInvalidInput, "A share link lasts between 1 second and 7 days")
	}
	ctx, cancel := context.WithTimeout(context.Background(), service.operationTimeout())
	defer cancel()
	var link domain.ShareLink
	err := service.run(ctx, sessionID, true, func(fileSystem remote.FileSystem) error {
		sharer, canShare := fileSystem.(remote.Sharer)
		if !canShare {
			return failures.New(failures.KindNotSupported, "This connection cannot make share links")
		}
		var shareErr error
		link, shareErr = sharer.ShareLink(ctx, path, time.Duration(seconds)*time.Second)
		return shareErr
	})
	return link, err
}

// unfinishedUploadAge is the age above which an incomplete multipart upload
// is listed for cleanup.
const unfinishedUploadAge = 24 * time.Hour

// UnfinishedUploads lists the incomplete multipart uploads older than a day
// under a bucket path.
func (service *Service) UnfinishedUploads(sessionID string, path string) ([]domain.UnfinishedUpload, error) {
	ctx, cancel := context.WithTimeout(context.Background(), service.operationTimeout())
	defer cancel()
	var uploads []domain.UnfinishedUpload
	err := service.run(ctx, sessionID, true, func(fileSystem remote.FileSystem) error {
		store, err := objectStore(fileSystem)
		if err != nil {
			return err
		}
		uploads, err = store.UnfinishedUploads(ctx, path, unfinishedUploadAge)
		return err
	})
	if uploads == nil {
		uploads = []domain.UnfinishedUpload{}
	}
	return uploads, err
}

// AbortUploads removes incomplete multipart uploads.
func (service *Service) AbortUploads(sessionID string, path string, uploads []domain.UnfinishedUpload) error {
	ctx, cancel := context.WithTimeout(context.Background(), service.operationTimeout())
	defer cancel()
	return service.run(ctx, sessionID, false, func(fileSystem remote.FileSystem) error {
		store, err := objectStore(fileSystem)
		if err != nil {
			return err
		}
		return store.AbortUploads(ctx, path, uploads)
	})
}
