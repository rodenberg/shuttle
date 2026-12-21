package secrets

import (
	"fmt"
	"strconv"
	"strings"
)

// maximumCredentialSize is the largest secret Credential Manager keeps in
// one credential (CRED_MAX_CREDENTIAL_BLOB_SIZE). Longer secrets, such as
// some AWS session tokens, are split over several credentials.
const maximumCredentialSize = 5 * 512

// partsPrefix starts the comment of a credential that holds the first part
// of a longer secret, followed by the number of parts.
const partsPrefix = "parts:"

// credentialTarget names the credential that holds a part of a secret, the
// first part being 1.
func credentialTarget(name string, part int) string {
	if part <= 1 {
		return serviceName + ":" + name
	}
	return fmt.Sprintf("%s:%s#%d", serviceName, name, part)
}

// splitSecret cuts a secret into parts that each fit in a credential.
func splitSecret(value []byte, size int) [][]byte {
	if len(value) <= size {
		return [][]byte{value}
	}
	parts := [][]byte{}
	for start := 0; start < len(value); start += size {
		parts = append(parts, value[start:min(start+size, len(value))])
	}
	return parts
}

// partsComment writes the number of parts in the comment of the first
// credential; a secret in one part has no comment.
func partsComment(count int) string {
	if count <= 1 {
		return ""
	}
	return partsPrefix + strconv.Itoa(count)
}

// partsOf reads the number of parts from the comment of the first
// credential.
func partsOf(comment string) int {
	count, err := strconv.Atoi(strings.TrimPrefix(comment, partsPrefix))
	if !strings.HasPrefix(comment, partsPrefix) || err != nil || count < 1 {
		return 1
	}
	return count
}
