package ftp

import (
	"strconv"
	"strings"
)

// Lengths of the permission field of an ls line, with and without the ACL
// marker.
const (
	permissionFieldLength        = 10
	permissionFieldWithACLLength = 11
	// unixFieldsBeforeName are mode, links, owner, group, size, month, day,
	// time or year.
	unixFieldsBeforeName = 8
	linkArrow            = " -> "
)

// lineDetails is what a raw listing line says that the library drops: the
// permissions, the owner and group, and for MLSD the link facts.
type lineDetails struct {
	permissions string
	owner       string
	group       string
	link        bool
	linkTarget  string
}

// parseDetails reads the raw lines of a LIST or MLSD reply, keyed by the
// name of the entry. Lines it cannot read are left out.
func parseDetails(lines []string) map[string]lineDetails {
	details := map[string]lineDetails{}
	for _, line := range lines {
		if name, detail, ok := parseMachineLine(line); ok {
			details[name] = detail
			continue
		}
		if name, detail, ok := parseUnixLine(line); ok {
			details[name] = detail
		}
	}
	return details
}

// parseMachineLine reads an MLSD line: facts separated by semicolons, a
// space, then the name.
func parseMachineLine(line string) (string, lineDetails, bool) {
	space := strings.IndexByte(line, ' ')
	semicolon := strings.IndexByte(line, ';')
	if space < 0 || semicolon < 0 || semicolon > space {
		return "", lineDetails{}, false
	}
	name := line[space+1:]
	detail := lineDetails{}
	var unixMode string
	var fileType string
	for _, fact := range strings.Split(strings.TrimSuffix(line[:space], ";"), ";") {
		key, value, found := strings.Cut(fact, "=")
		if !found {
			continue
		}
		switch strings.ToLower(key) {
		case "type":
			lowered := strings.ToLower(value)
			fileType = lowered
			if strings.HasPrefix(lowered, "os.unix=slink") || strings.HasPrefix(lowered, "os.unix=symlink") {
				detail.link = true
				if _, target, hasTarget := strings.Cut(value, ":"); hasTarget {
					detail.linkTarget = target
				}
			}
		case "unix.mode":
			unixMode = value
		case "unix.owner", "unix.uid":
			if detail.owner == "" || strings.EqualFold(key, "unix.owner") {
				detail.owner = value
			}
		case "unix.group", "unix.gid":
			if detail.group == "" || strings.EqualFold(key, "unix.group") {
				detail.group = value
			}
		}
	}
	if unixMode != "" {
		if mode, err := strconv.ParseUint(unixMode, 8, 32); err == nil {
			detail.permissions = permissionText(uint32(mode), typeCharacter(fileType, detail.link))
		}
	}
	return name, detail, true
}

func typeCharacter(fileType string, link bool) byte {
	switch {
	case link:
		return 'l'
	case fileType == "dir" || fileType == "cdir" || fileType == "pdir":
		return 'd'
	}
	return '-'
}

// permissionText writes a mode the way ls does, such as "-rw-r--r--".
func permissionText(mode uint32, kind byte) string {
	const letters = "rwxrwxrwx"
	text := []byte{kind}
	for position := 0; position < len(letters); position++ {
		if mode&(1<<uint(len(letters)-1-position)) != 0 {
			text = append(text, letters[position])
		} else {
			text = append(text, '-')
		}
	}
	return string(text)
}

// parseUnixLine reads an ls -l line: mode, links, owner, group, size, date
// in three fields, then the name and for a link its target.
func parseUnixLine(line string) (string, lineDetails, bool) {
	firstSpace := strings.IndexByte(line, ' ')
	if firstSpace != permissionFieldLength && (firstSpace != permissionFieldWithACLLength || line[permissionFieldLength] != '+') {
		return "", lineDetails{}, false
	}
	if !strings.ContainsRune("-dlcbps", rune(line[0])) {
		return "", lineDetails{}, false
	}
	fields, rest := splitFields(line, unixFieldsBeforeName)
	if len(fields) < unixFieldsBeforeName || rest == "" {
		return "", lineDetails{}, false
	}
	detail := lineDetails{permissions: fields[0][:permissionFieldLength], owner: fields[2], group: fields[3]}
	name := rest
	if line[0] == 'l' {
		detail.link = true
		if arrow := strings.Index(rest, linkArrow); arrow > 0 {
			name = rest[:arrow]
			detail.linkTarget = rest[arrow+len(linkArrow):]
		}
	}
	return name, detail, true
}

// splitFields takes count fields separated by spaces and returns them with
// the rest of the line, whose spaces are kept (names may hold spaces).
func splitFields(line string, count int) ([]string, string) {
	fields := []string{}
	rest := line
	for len(fields) < count {
		rest = strings.TrimLeft(rest, " ")
		if rest == "" {
			return fields, ""
		}
		end := strings.IndexByte(rest, ' ')
		if end < 0 {
			fields = append(fields, rest)
			return fields, ""
		}
		fields = append(fields, rest[:end])
		rest = rest[end+1:]
	}
	return fields, strings.TrimLeft(rest, " ")
}
