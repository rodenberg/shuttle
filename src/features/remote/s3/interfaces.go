package s3

import "shuttle/src/features/remote"

// The optional interfaces S3 offers, checked at compile time.
var (
	_ remote.FileSystem  = (*FileSystem)(nil)
	_ remote.Atomic      = (*FileSystem)(nil)
	_ remote.Copier      = (*FileSystem)(nil)
	_ remote.Sharer      = (*FileSystem)(nil)
	_ remote.ObjectStore = (*FileSystem)(nil)
	_ remote.Pinger      = (*FileSystem)(nil)
	_ remote.Resumable   = (*singleWriter)(nil)
	_ remote.Resumable   = (*multipartWriter)(nil)
	_ remote.Dialer      = remote.DialerFunc(Dial)
)
