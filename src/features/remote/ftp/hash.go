package ftp

import (
	"context"
	"strings"

	ftplibrary "github.com/jlaffaye/ftp"

	"shuttle/src/shared/failures"
)

// hashLengths are the lengths in hexadecimal of the digests the server may
// return.
var hashLengths = map[string]int{"md5": 32, "sha1": 40, "sha256": 64, "sha512": 128}

// hashNames are the names the HASH command uses for each algorithm.
var hashNames = map[string]string{"md5": "MD5", "sha1": "SHA-1", "sha256": "SHA-256", "sha512": "SHA-512"}

// extendedHashCommands are the older one-command extensions.
var extendedHashCommands = map[string]string{"md5": "XMD5", "sha1": "XSHA1", "sha256": "XSHA256", "sha512": "XSHA512"}

// hashCommand returns the command computing the algorithm on the server:
// "HASH" when the HASH extension lists it, an X command, or empty.
func (fileSystem *FileSystem) hashCommand(algorithm string) string {
	algorithm = strings.ToLower(algorithm)
	if command, found := extendedHashCommands[algorithm]; found && fileSystem.features.has(command) {
		return command
	}
	if listed, found := fileSystem.features["HASH"]; found {
		name := hashNames[algorithm]
		for _, offered := range strings.Split(listed, ";") {
			if name != "" && strings.EqualFold(strings.TrimSuffix(strings.TrimSpace(offered), "*"), name) {
				return "HASH"
			}
		}
	}
	return ""
}

// Hash returns the checksum the server computes, in lowercase hexadecimal.
func (fileSystem *FileSystem) Hash(ctx context.Context, path string, algorithm string) (string, error) {
	algorithm = strings.ToLower(algorithm)
	command := fileSystem.hashCommand(algorithm)
	if command == "" {
		return "", failures.New(failures.KindNotSupported, "This server cannot compute "+algorithm+" checksums")
	}
	if err := fileSystem.acquire(ctx); err != nil {
		return "", err
	}
	defer fileSystem.release()
	if command == "HASH" {
		if _, _, err := rawCommand(fileSystem.connection, anyReply, "OPTS HASH %s", hashNames[algorithm]); err != nil {
			return "", mapError(err, path, operationRead)
		}
	}
	_, message, err := rawCommand(fileSystem.connection, ftplibrary.StatusFile, "%s %s", command, fileSystem.serverPath(path))
	if err != nil {
		// Some servers answer the X commands with 250.
		reply, isReply := replyOf(err)
		if !isReply || reply.Code != ftplibrary.StatusRequestedFileActionOK {
			return "", mapError(err, path, operationRead)
		}
		message = reply.Msg
	}
	if digest := findDigest(message, hashLengths[algorithm]); digest != "" {
		return digest, nil
	}
	return "", failures.New(failures.KindNotSupported, "The server sent a checksum this application cannot read: "+message)
}

// findDigest returns the first word of the reply that is a digest of the
// given length.
func findDigest(message string, length int) string {
	for _, word := range strings.Fields(message) {
		if len(word) == length && isHexadecimal(word) {
			return strings.ToLower(word)
		}
	}
	return ""
}

func isHexadecimal(word string) bool {
	for _, character := range word {
		if !strings.ContainsRune("0123456789abcdefABCDEF", character) {
			return false
		}
	}
	return true
}
