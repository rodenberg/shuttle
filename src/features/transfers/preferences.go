package transfers

import (
	"time"

	"shuttle/src/domain"
	"shuttle/src/shared/preferences"
)

// Setting keys owned by the transfers feature.
const (
	keyMaximumConcurrent  = "transfers.maxConcurrent"
	keyDownloadLimit      = "transfers.downloadLimit"
	keyUploadLimit        = "transfers.uploadLimit"
	keyRetryCount         = "transfers.retryCount"
	keyRetryDelaySeconds  = "transfers.retryDelaySeconds"
	keyKeepQueue          = "transfers.keepQueue"
	keyUploadConflict     = "transfers.uploadConflict"
	keyDownloadConflict   = "transfers.downloadConflict"
	keyTemporaryName      = "transfers.temporaryName"
	keyVerify             = "transfers.verify"
	keyPreserveTimes      = "transfers.preserveTimes"
	keySkipPatterns       = "transfers.skipPatterns"
	keyKeepAwake          = "transfers.keepAwake"
	keyHistoryDays        = "transfers.historyDays"
	keyMultipartThreshold = "s3.multipartThresholdBytes"
	keyPartSize           = "s3.partSizeBytes"
	keyPartConcurrency    = "s3.partConcurrency"
	keyAbortFailedUploads = "s3.abortFailedUploads"
	keyShareLinkSeconds   = "s3.shareLinkSeconds"
)

const (
	defaultMaximumConcurrent  = 4
	maximumConcurrent         = 10
	defaultRetryCount         = 2
	maximumRetryCount         = 10
	defaultRetryDelaySeconds  = 5
	maximumRetryDelaySeconds  = 600
	defaultHistoryDays        = 30
	maximumHistoryDays        = 3650
	mebibyte                  = 1024 * 1024
	defaultMultipartThreshold = 64 * mebibyte
	minimumPartSize           = 5 * mebibyte
	defaultPartSize           = 16 * mebibyte
	maximumPartSize           = 5 * 1024 * mebibyte
	defaultPartConcurrency    = 4
	maximumPartConcurrency    = 16
	defaultShareLinkSeconds   = 24 * 60 * 60
	maximumShareLinkSeconds   = 7 * 24 * 60 * 60
	maximumBytesPerSecond     = 1 << 40
)

// defaultSkipPatterns are names not uploaded from folders.
var defaultSkipPatterns = []string{".DS_Store", "Thumbs.db", ".git"}

// Preferences are the settings of the queue, of existing files and of S3
// uploads.
type Preferences struct {
	MaximumConcurrent  int      `json:"maximumConcurrent"`
	DownloadLimit      int64    `json:"downloadLimit"`
	UploadLimit        int64    `json:"uploadLimit"`
	RetryCount         int      `json:"retryCount"`
	RetryDelaySeconds  int      `json:"retryDelaySeconds"`
	KeepQueue          bool     `json:"keepQueue"`
	UploadConflict     string   `json:"uploadConflict"`
	DownloadConflict   string   `json:"downloadConflict"`
	TemporaryName      bool     `json:"temporaryName"`
	Verify             bool     `json:"verify"`
	PreserveTimes      bool     `json:"preserveTimes"`
	SkipPatterns       []string `json:"skipPatterns"`
	KeepAwake          bool     `json:"keepAwake"`
	HistoryDays        int      `json:"historyDays"`
	MultipartThreshold int64    `json:"multipartThreshold"`
	PartSize           int64    `json:"partSize"`
	PartConcurrency    int      `json:"partConcurrency"`
	AbortFailedUploads bool     `json:"abortFailedUploads"`
	ShareLinkSeconds   int      `json:"shareLinkSeconds"`
}

func readPreferences(store preferences.Store) Preferences {
	skip := append([]string{}, defaultSkipPatterns...)
	preferences.JSON(store, keySkipPatterns, &skip)
	return Preferences{
		MaximumConcurrent:  preferences.Int(store, keyMaximumConcurrent, defaultMaximumConcurrent, 1, maximumConcurrent),
		DownloadLimit:      int64(preferences.Int(store, keyDownloadLimit, 0, 0, maximumBytesPerSecond)),
		UploadLimit:        int64(preferences.Int(store, keyUploadLimit, 0, 0, maximumBytesPerSecond)),
		RetryCount:         preferences.Int(store, keyRetryCount, defaultRetryCount, 0, maximumRetryCount),
		RetryDelaySeconds:  preferences.Int(store, keyRetryDelaySeconds, defaultRetryDelaySeconds, 0, maximumRetryDelaySeconds),
		KeepQueue:          preferences.Bool(store, keyKeepQueue, true),
		UploadConflict:     preferences.Text(store, keyUploadConflict, domain.ConflictAsk, domain.ConflictPolicies...),
		DownloadConflict:   preferences.Text(store, keyDownloadConflict, domain.ConflictOverwriteIfNewer, domain.ConflictPolicies...),
		TemporaryName:      preferences.Bool(store, keyTemporaryName, true),
		Verify:             preferences.Bool(store, keyVerify, true),
		PreserveTimes:      preferences.Bool(store, keyPreserveTimes, true),
		SkipPatterns:       skip,
		KeepAwake:          preferences.Bool(store, keyKeepAwake, true),
		HistoryDays:        preferences.Int(store, keyHistoryDays, defaultHistoryDays, 1, maximumHistoryDays),
		MultipartThreshold: int64(preferences.Int(store, keyMultipartThreshold, defaultMultipartThreshold, minimumPartSize, maximumPartSize)),
		PartSize:           int64(preferences.Int(store, keyPartSize, defaultPartSize, minimumPartSize, maximumPartSize)),
		PartConcurrency:    preferences.Int(store, keyPartConcurrency, defaultPartConcurrency, 1, maximumPartConcurrency),
		AbortFailedUploads: preferences.Bool(store, keyAbortFailedUploads, true),
		ShareLinkSeconds:   preferences.Int(store, keyShareLinkSeconds, defaultShareLinkSeconds, 1, maximumShareLinkSeconds),
	}
}

func writePreferences(store preferences.Store, values Preferences) error {
	if values.SkipPatterns == nil {
		values.SkipPatterns = []string{}
	}
	writes := []func() error{
		func() error {
			return preferences.SetInt(store, keyMaximumConcurrent, clamp(values.MaximumConcurrent, 1, maximumConcurrent))
		},
		func() error { return preferences.SetInt(store, keyDownloadLimit, int(max(0, values.DownloadLimit))) },
		func() error { return preferences.SetInt(store, keyUploadLimit, int(max(0, values.UploadLimit))) },
		func() error {
			return preferences.SetInt(store, keyRetryCount, clamp(values.RetryCount, 0, maximumRetryCount))
		},
		func() error {
			return preferences.SetInt(store, keyRetryDelaySeconds, clamp(values.RetryDelaySeconds, 0, maximumRetryDelaySeconds))
		},
		func() error { return preferences.SetBool(store, keyKeepQueue, values.KeepQueue) },
		func() error {
			return store.Set(keyUploadConflict, validPolicy(values.UploadConflict, domain.ConflictAsk))
		},
		func() error {
			return store.Set(keyDownloadConflict, validPolicy(values.DownloadConflict, domain.ConflictOverwriteIfNewer))
		},
		func() error { return preferences.SetBool(store, keyTemporaryName, values.TemporaryName) },
		func() error { return preferences.SetBool(store, keyVerify, values.Verify) },
		func() error { return preferences.SetBool(store, keyPreserveTimes, values.PreserveTimes) },
		func() error { return preferences.SetJSON(store, keySkipPatterns, values.SkipPatterns) },
		func() error { return preferences.SetBool(store, keyKeepAwake, values.KeepAwake) },
		func() error {
			return preferences.SetInt(store, keyHistoryDays, clamp(values.HistoryDays, 1, maximumHistoryDays))
		},
		func() error {
			return preferences.SetInt(store, keyMultipartThreshold, int(max(minimumPartSize, min(values.MultipartThreshold, maximumPartSize))))
		},
		func() error {
			return preferences.SetInt(store, keyPartSize, int(max(minimumPartSize, min(values.PartSize, maximumPartSize))))
		},
		func() error {
			return preferences.SetInt(store, keyPartConcurrency, clamp(values.PartConcurrency, 1, maximumPartConcurrency))
		},
		func() error { return preferences.SetBool(store, keyAbortFailedUploads, values.AbortFailedUploads) },
		func() error {
			return preferences.SetInt(store, keyShareLinkSeconds, clamp(values.ShareLinkSeconds, 1, maximumShareLinkSeconds))
		},
	}
	for _, write := range writes {
		if err := write(); err != nil {
			return err
		}
	}
	return nil
}

func clamp(value int, minimum int, maximum int) int {
	return max(minimum, min(value, maximum))
}

func validPolicy(policy string, fallback string) string {
	for _, candidate := range domain.ConflictPolicies {
		if candidate == policy {
			return policy
		}
	}
	return fallback
}

func (values Preferences) retryDelay() time.Duration {
	return time.Duration(values.RetryDelaySeconds) * time.Second
}
