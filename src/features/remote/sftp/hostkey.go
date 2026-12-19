package sftp

import (
	"fmt"
	"net"
	"strconv"

	"golang.org/x/crypto/ssh"

	"shuttle/src/domain"
	"shuttle/src/features/remote"
	"shuttle/src/shared/failures"
	"shuttle/src/shared/sshconfiguration"
)

// hostKeyCallback checks the key of the server against known_hosts, shared
// with OpenSSH. An unknown key asks the user; a changed key is a hard stop
// unless the user replaces the saved key.
func (connectionDialer *dialer) hostKeyCallback(destination target) ssh.HostKeyCallback {
	return func(_ string, _ net.Addr, key ssh.PublicKey) error {
		connectionDialer.hostKey = key
		result, err := connectionDialer.knownHosts.Check(destination.hostName, destination.port, key)
		if err != nil {
			connectionDialer.log(remote.LogInfo, "known_hosts could not be read: "+err.Error())
		}
		switch result.Status {
		case sshconfiguration.KnownHostMatches:
			connectionDialer.hostKeyState = hostKeyVerified
			connectionDialer.log(remote.LogInfo, "Host key "+key.Type()+" matches known_hosts")
			return nil
		case sshconfiguration.KnownHostChanged:
			return connectionDialer.confirmChangedKey(destination, key, result)
		default:
			return connectionDialer.confirmUnknownKey(destination, key)
		}
	}
}

func (connectionDialer *dialer) confirmUnknownKey(destination target, key ssh.PublicKey) error {
	answer, err := connectionDialer.ask(domain.Prompt{
		Kind:  domain.PromptHostKey,
		Title: "Unknown host key",
		Message: fmt.Sprintf("shuttle has never connected to %s before. Check that the fingerprint matches the one "+
			"of the server (ask its administrator, or run ssh-keygen -lf on the server) before you trust it.", destination.hostName),
		Details: map[string]string{
			"host":              destination.hostName,
			"port":              strconv.Itoa(destination.port),
			"keyType":           key.Type(),
			"fingerprintSha256": sshconfiguration.FingerprintSHA256(key),
			"fingerprintMd5":    sshconfiguration.FingerprintMD5(key),
			"knownHostsFile":    connectionDialer.knownHosts.Path(),
		},
		Choices: []string{domain.ChoiceCancel, domain.ChoiceConnectOnce, domain.ChoiceTrust},
	})
	if err != nil {
		if failures.Is(err, failures.KindNoAnswer) || failures.Is(err, failures.KindCanceled) {
			connectionDialer.failure = err
			return err
		}
		connectionDialer.failure = failures.Wrap(failures.KindDenied,
			"The host key of "+destination.hostName+" is not saved yet. Connect from a tab first to check and trust it.", err)
		return connectionDialer.failure
	}
	switch answer.Choice {
	case domain.ChoiceTrust:
		if err := connectionDialer.knownHosts.Add(destination.hostName, destination.port, key); err != nil {
			connectionDialer.log(remote.LogInfo, "The key could not be saved in known_hosts: "+err.Error())
			connectionDialer.hostKeyState = hostKeyNotSaved
			return nil
		}
		connectionDialer.hostKeyState = hostKeyTrusted
		connectionDialer.log(remote.LogInfo, "Host key "+key.Type()+" saved in known_hosts")
		return nil
	case domain.ChoiceConnectOnce:
		connectionDialer.hostKeyState = hostKeyNotSaved
		connectionDialer.log(remote.LogInfo, "Host key "+key.Type()+" accepted for this connection only")
		return nil
	default:
		connectionDialer.failure = failures.New(failures.KindDenied, "The host key of "+destination.hostName+" was not trusted")
		return connectionDialer.failure
	}
}

func (connectionDialer *dialer) confirmChangedKey(destination target, key ssh.PublicKey, result sshconfiguration.KnownHostResult) error {
	changed := failures.New(failures.KindHostKeyChanged,
		"The host key of "+destination.hostName+" changed. Someone could be intercepting the connection.")
	answer, err := connectionDialer.ask(domain.Prompt{
		Kind:  domain.PromptChangedHostKey,
		Title: "The host key of " + destination.hostName + " changed",
		Message: "The server sent a different key than the one saved in known_hosts. Someone could be intercepting " +
			"the connection, or the server was reinstalled. Ask its administrator before you replace the saved key.",
		Details: map[string]string{
			"host":                 destination.hostName,
			"port":                 strconv.Itoa(destination.port),
			"keyType":              key.Type(),
			"oldFingerprintSha256": sshconfiguration.FingerprintSHA256(result.SavedKey),
			"newFingerprintSha256": sshconfiguration.FingerprintSHA256(key),
			"knownHostsFile":       result.SavedInFile,
			"knownHostsLine":       strconv.Itoa(result.SavedLine),
		},
		Choices: []string{domain.ChoiceCancel, domain.ChoiceReplace},
	})
	if err != nil || answer.Choice != domain.ChoiceReplace {
		connectionDialer.failure = changed
		return changed
	}
	if err := connectionDialer.knownHosts.Replace(destination.hostName, destination.port, key); err != nil {
		connectionDialer.failure = failures.Wrap(failures.KindPermissionDenied, "The new key could not be saved in known_hosts", err)
		return connectionDialer.failure
	}
	connectionDialer.hostKeyState = hostKeyTrusted
	connectionDialer.log(remote.LogInfo, "Host key "+key.Type()+" replaced in known_hosts")
	return nil
}
