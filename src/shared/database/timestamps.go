package database

import "time"

// FormatTime stores times as RFC 3339 text in UTC, which sorts correctly.
func FormatTime(value time.Time) string {
	return value.UTC().Format(time.RFC3339Nano)
}

// ParseTime reads a time written by FormatTime; malformed text gives the zero
// time.
func ParseTime(value string) time.Time {
	parsed, _ := time.Parse(time.RFC3339Nano, value)
	return parsed
}
