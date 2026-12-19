package transfers

import (
	"time"

	"shuttle/src/domain"
)

// Actions decided for a file that already exists.
const (
	actionWrite    = "write"
	actionSkip     = "skip"
	actionResume   = "resume"
	actionKeepBoth = "keepBoth"
	actionAsk      = "ask"
)

// Date tolerances of "overwrite if newer": clocks differ a little, and FTP
// listings without MLSD only give minutes.
const (
	dateTolerance       = 2 * time.Second
	minuteDateTolerance = 60 * time.Second
)

// decide applies a conflict policy to a source and the destination that
// already exists.
func decide(policy string, source domain.Entry, destination domain.Entry, minutePrecision bool) string {
	tolerance := dateTolerance
	if minutePrecision {
		tolerance = minuteDateTolerance
	}
	switch policy {
	case domain.ConflictOverwrite:
		return actionWrite
	case domain.ConflictOverwriteIfNewer:
		if source.ModifiedAt.After(destination.ModifiedAt.Add(tolerance)) {
			return actionWrite
		}
		return actionSkip
	case domain.ConflictOverwriteIfSizeDiffers:
		if source.Size != destination.Size {
			return actionWrite
		}
		return actionSkip
	case domain.ConflictResume:
		switch {
		case destination.Size < source.Size:
			return actionResume
		case destination.Size == source.Size:
			return actionSkip
		default:
			return actionWrite
		}
	case domain.ConflictKeepBoth:
		return actionKeepBoth
	case domain.ConflictSkip:
		return actionSkip
	}
	return actionAsk
}

// actionOfChoice maps the answer of the conflict prompt to an action.
func actionOfChoice(choice string) string {
	switch choice {
	case domain.ConflictOverwrite:
		return actionWrite
	case domain.ConflictResume:
		return actionResume
	case domain.ConflictKeepBoth:
		return actionKeepBoth
	case domain.ConflictSkip:
		return actionSkip
	}
	return ""
}

// newer tells which side of a conflict is newer, for the prompt.
func newer(source domain.Entry, destination domain.Entry, minutePrecision bool) string {
	tolerance := dateTolerance
	if minutePrecision {
		tolerance = minuteDateTolerance
	}
	switch {
	case source.ModifiedAt.After(destination.ModifiedAt.Add(tolerance)):
		return "source"
	case destination.ModifiedAt.After(source.ModifiedAt.Add(tolerance)):
		return "destination"
	}
	return "same"
}
