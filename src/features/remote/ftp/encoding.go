package ftp

import (
	"fmt"
	"strings"

	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/charmap"
	"golang.org/x/text/encoding/ianaindex"

	"shuttle/src/shared/failures"
)

const utf8Encoding = "utf-8"

// knownEncodings are the names old servers commonly use, besides what the
// IANA index knows.
var knownEncodings = map[string]encoding.Encoding{
	"latin1":       charmap.ISO8859_1,
	"latin-1":      charmap.ISO8859_1,
	"iso-8859-1":   charmap.ISO8859_1,
	"iso8859-1":    charmap.ISO8859_1,
	"iso-8859-15":  charmap.ISO8859_15,
	"latin9":       charmap.ISO8859_15,
	"windows-1252": charmap.Windows1252,
	"cp1252":       charmap.Windows1252,
	"windows-1251": charmap.Windows1251,
	"cp1251":       charmap.Windows1251,
	"cp437":        charmap.CodePage437,
	"cp850":        charmap.CodePage850,
	"koi8-r":       charmap.KOI8R,
}

// nameEncoding converts file names between the server's encoding and UTF-8.
// It is nil for UTF-8 servers, which need no conversion.
type nameEncoding struct {
	encoding encoding.Encoding
}

// newNameEncoding returns the conversion for an encoding name, nil for
// UTF-8.
func newNameEncoding(name string) (*nameEncoding, error) {
	normalized := strings.ToLower(strings.TrimSpace(name))
	if normalized == "" || normalized == utf8Encoding || normalized == "utf8" {
		return nil, nil
	}
	if known, found := knownEncodings[normalized]; found {
		return &nameEncoding{encoding: known}, nil
	}
	found, err := ianaindex.IANA.Encoding(normalized)
	if err != nil || found == nil {
		return nil, failures.New(failures.KindInvalidInput, fmt.Sprintf("Unknown file name encoding %s", name))
	}
	return &nameEncoding{encoding: found}, nil
}

// toServer converts a UTF-8 path to the bytes the server expects.
func (conversion *nameEncoding) toServer(path string) string {
	if conversion == nil {
		return path
	}
	converted, err := conversion.encoding.NewEncoder().String(path)
	if err != nil {
		return path
	}
	return converted
}

// fromServer converts a name the server sent to UTF-8.
func (conversion *nameEncoding) fromServer(name string) string {
	if conversion == nil {
		return name
	}
	converted, err := conversion.encoding.NewDecoder().String(name)
	if err != nil {
		return name
	}
	return converted
}
