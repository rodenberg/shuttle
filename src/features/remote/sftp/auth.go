package sftp

import (
	"errors"
	"fmt"
	"net"
	"os"
	"strings"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/agent"

	"shuttle/src/domain"
	"shuttle/src/features/remote"
	"shuttle/src/shared/failures"
	"shuttle/src/shared/sshconfiguration"
)

const (
	// passwordTries is how many passwords one sign-in accepts before it
	// gives up, the first being the stored one.
	passwordTries = 3
	// passphraseTries is how many times a wrong passphrase is asked again.
	passphraseTries        = 3
	agentSocketVariable    = "SSH_AUTH_SOCK"
	passwordQuestionMarker = "password"
)

// authenticationMethods returns the sign-in methods in the order of the
// plan: keys first, then the password, then codes.
func (connectionDialer *dialer) authenticationMethods(destination target) []ssh.AuthMethod {
	switch connectionDialer.connection.Authentication {
	case domain.AuthenticationKeyFile:
		return []ssh.AuthMethod{
			ssh.PublicKeysCallback(func() ([]ssh.Signer, error) { return connectionDialer.keyFileSigners(destination) }),
			connectionDialer.keyboardInteractive(),
		}
	case domain.AuthenticationPassword:
		return []ssh.AuthMethod{connectionDialer.passwordMethod(destination), connectionDialer.keyboardInteractive()}
	default:
		return []ssh.AuthMethod{
			ssh.PublicKeysCallback(func() ([]ssh.Signer, error) { return connectionDialer.automaticSigners(destination), nil }),
			connectionDialer.passwordMethod(destination),
			connectionDialer.keyboardInteractive(),
		}
	}
}

// keyFileSigners loads the key file of the connection, asking for its
// passphrase when needed.
func (connectionDialer *dialer) keyFileSigners(destination target) ([]ssh.Signer, error) {
	path := ""
	if connectionDialer.connection.SFTP != nil {
		path = sshconfiguration.ExpandPath(strings.TrimSpace(connectionDialer.connection.SFTP.IdentityFile), connectionDialer.home)
	}
	if path == "" && len(destination.identityFiles) > 0 {
		path = destination.identityFiles[0]
	}
	if path == "" {
		connectionDialer.failure = failures.New(failures.KindInvalidInput, "No key file is set for this connection")
		return nil, connectionDialer.failure
	}
	connectionDialer.log(remote.LogInfo, "Signing in with the key "+path)
	signer, err := connectionDialer.loadKey(path, true)
	if err != nil {
		if connectionDialer.failure == nil {
			connectionDialer.failure = err
		}
		return nil, err
	}
	return []ssh.Signer{signer}, nil
}

// automaticSigners gathers the keys OpenSSH would try: the agent, the
// identity files of the configuration, then the default keys. A key that
// cannot be read is skipped.
func (connectionDialer *dialer) automaticSigners(destination target) []ssh.Signer {
	signers := []ssh.Signer{}
	seen := map[string]bool{}
	add := func(signer ssh.Signer) {
		key := string(signer.PublicKey().Marshal())
		if !seen[key] {
			seen[key] = true
			signers = append(signers, signer)
		}
	}

	allowed := connectionDialer.configuredPublicKeys(destination)
	for _, signer := range connectionDialer.agentSigners(destination) {
		if destination.identitiesOnly && len(destination.identityFiles) > 0 && !allowed[string(signer.PublicKey().Marshal())] {
			continue
		}
		add(signer)
	}
	agentFound := len(signers) > 0

	files := destination.identityFiles
	askPassphrase := true
	if len(files) == 0 {
		files = sshconfiguration.DefaultIdentityFiles(connectionDialer.home)
		// The agent usually holds the default keys: no question then.
		askPassphrase = !agentFound
	}
	for _, path := range files {
		signer, err := connectionDialer.loadKey(path, askPassphrase)
		if err != nil {
			connectionDialer.log(remote.LogInfo, "Skipping the key "+path+": "+failures.MessageOf(err))
			continue
		}
		add(signer)
	}
	connectionDialer.log(remote.LogInfo, fmt.Sprintf("Trying %d keys", len(signers)))
	return signers
}

// configuredPublicKeys reads the .pub files next to the configured
// identity files, to filter the agent keys under IdentitiesOnly.
func (connectionDialer *dialer) configuredPublicKeys(destination target) map[string]bool {
	keys := map[string]bool{}
	for _, path := range destination.identityFiles {
		content, err := os.ReadFile(path + ".pub")
		if err != nil {
			continue
		}
		if key, _, _, _, err := ssh.ParseAuthorizedKey(content); err == nil {
			keys[string(key.Marshal())] = true
		}
	}
	return keys
}

// agentSigners returns the keys of the agent the configuration or
// SSH_AUTH_SOCK points at, such as 1Password or Secretive.
func (connectionDialer *dialer) agentSigners(destination target) []ssh.Signer {
	socket := destination.identityAgent
	if socket == "" || socket == agentSocketVariable || socket == "$"+agentSocketVariable {
		socket = os.Getenv(agentSocketVariable)
	}
	if socket == "" {
		return nil
	}
	connection, err := net.DialTimeout("unix", socket, connectionDialer.timeout)
	if err != nil {
		connectionDialer.log(remote.LogInfo, "The SSH agent cannot be reached: "+err.Error())
		return nil
	}
	// The agent signs during the sign-in: it stays open until the end.
	connectionDialer.closers = append(connectionDialer.closers, func() { connection.Close() })
	signers, err := agent.NewClient(connection).Signers()
	if err != nil {
		connectionDialer.log(remote.LogInfo, "The SSH agent did not list its keys: "+err.Error())
		return nil
	}
	connectionDialer.log(remote.LogInfo, fmt.Sprintf("The SSH agent offers %d keys", len(signers)))
	return signers
}

// loadKey reads a private key, using the stored passphrase or asking for
// it when ask is true.
func (connectionDialer *dialer) loadKey(path string, ask bool) (ssh.Signer, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, failures.Wrap(failures.KindNotFound, "The key file "+path+" does not exist", err)
		}
		return nil, failures.Wrap(failures.KindPermissionDenied, "The key file "+path+" cannot be read", err)
	}
	signer, err := ssh.ParsePrivateKey(content)
	if err == nil {
		return signer, nil
	}
	var missing *ssh.PassphraseMissingError
	if !errors.As(err, &missing) {
		return nil, failures.Wrap(failures.KindInvalidInput, "The key file "+path+" is not a private key shuttle can read", err)
	}

	if stored, found := connectionDialer.secret(domain.SecretPassphrase); found {
		if signer, err := ssh.ParsePrivateKeyWithPassphrase(content, []byte(stored)); err == nil {
			return signer, nil
		}
	}
	if !ask {
		return nil, failures.New(failures.KindAuthenticationFailed, "The key "+path+" needs a passphrase")
	}
	message := "Type the passphrase of the key " + path + "."
	for attempt := 0; attempt < passphraseTries; attempt++ {
		answer, err := connectionDialer.ask(domain.Prompt{
			Kind:    domain.PromptSecret,
			Title:   "Passphrase of the key",
			Message: message,
			Details: map[string]string{"purpose": "passphrase", "keyFile": path, "host": connectionDialer.connection.Host},
			Choices: []string{domain.ChoiceCancel, domain.ChoiceContinue},
		})
		if err != nil {
			return nil, err
		}
		if answer.Choice == domain.ChoiceCancel {
			return nil, connectionDialer.cancelled("The sign-in was canceled")
		}
		signer, err := ssh.ParsePrivateKeyWithPassphrase(content, []byte(answer.Value))
		if err == nil {
			connectionDialer.pending = append(connectionDialer.pending, pendingSecret{name: domain.SecretPassphrase, value: answer.Value, persist: answer.Remember})
			return signer, nil
		}
		message = "That passphrase did not open the key " + path + ". Try again."
	}
	return nil, failures.New(failures.KindAuthenticationFailed, "The passphrase of the key "+path+" is wrong")
}

// passwordMethod tries the stored password first, then asks for another one.
func (connectionDialer *dialer) passwordMethod(destination target) ssh.AuthMethod {
	attempt := 0
	return ssh.RetryableAuthMethod(ssh.PasswordCallback(func() (string, error) {
		attempt++
		if attempt == 1 {
			if stored, found := connectionDialer.secret(domain.SecretPassword); found && stored != "" {
				connectionDialer.log(remote.LogOut, "Signing in with the saved password")
				return stored, nil
			}
		}
		if !connectionDialer.canAsk() {
			if attempt > 1 {
				return "", failures.New(failures.KindAuthenticationFailed, destination.hostName+" refused the password of "+destination.user)
			}
			return "", failures.New(failures.KindAuthenticationFailed, "No password is saved for "+destination.user+" on "+destination.hostName)
		}
		message := "Type the password of " + destination.user + " on " + destination.hostName + "."
		if attempt > 1 {
			message = "The server refused the password. Type it again."
		}
		answer, err := connectionDialer.ask(domain.Prompt{
			Kind:    domain.PromptSecret,
			Title:   "Password",
			Message: message,
			Details: map[string]string{"purpose": "password", "host": destination.hostName, "user": destination.user},
			Choices: []string{domain.ChoiceCancel, domain.ChoiceContinue},
		})
		if err != nil {
			return "", err
		}
		if answer.Choice == domain.ChoiceCancel {
			return "", connectionDialer.cancelled("The sign-in was canceled")
		}
		connectionDialer.pending = append(connectionDialer.pending, pendingSecret{name: domain.SecretPassword, value: answer.Value, persist: answer.Remember})
		connectionDialer.log(remote.LogOut, "Signing in with a password")
		return answer.Value, nil
	}), passwordTries)
}

// keyboardInteractive answers the server's questions, such as a Duo or an
// authenticator code. A lone password question gets the stored password.
func (connectionDialer *dialer) keyboardInteractive() ssh.AuthMethod {
	usedPassword := false
	return ssh.KeyboardInteractive(func(name string, instruction string, questions []string, echos []bool) ([]string, error) {
		answers := make([]string, len(questions))
		for index, question := range questions {
			echo := index < len(echos) && echos[index]
			if !usedPassword && !echo && len(questions) == 1 && strings.Contains(strings.ToLower(question), passwordQuestionMarker) {
				if stored, found := connectionDialer.passwordForQuestion(); found {
					usedPassword = true
					answers[index] = stored
					continue
				}
			}
			connectionDialer.log(remote.LogIn, strings.TrimSpace(question))
			answer, err := connectionDialer.ask(domain.Prompt{
				Kind:    domain.PromptCode,
				Title:   firstNonEmpty(name, "The server asks"),
				Message: strings.TrimSpace(instruction),
				Details: map[string]string{"question": strings.TrimSpace(question), "instruction": strings.TrimSpace(instruction), "echo": fmt.Sprint(echo)},
				Choices: []string{domain.ChoiceCancel, domain.ChoiceContinue},
			})
			if err != nil {
				return nil, err
			}
			if answer.Choice == domain.ChoiceCancel {
				return nil, connectionDialer.cancelled("The sign-in was canceled")
			}
			answers[index] = answer.Value
		}
		return answers, nil
	})
}

// passwordForQuestion returns the stored password, or one typed earlier in
// this sign-in.
func (connectionDialer *dialer) passwordForQuestion() (string, bool) {
	for index := len(connectionDialer.pending) - 1; index >= 0; index-- {
		if connectionDialer.pending[index].name == domain.SecretPassword {
			return connectionDialer.pending[index].value, true
		}
	}
	stored, found := connectionDialer.secret(domain.SecretPassword)
	return stored, found && stored != ""
}

// canAsk tells whether this connection may put questions to the user.
func (connectionDialer *dialer) canAsk() bool {
	return connectionDialer.environment.Interactive && connectionDialer.environment.Prompts != nil
}

func (connectionDialer *dialer) secret(name string) (string, bool) {
	if connectionDialer.environment.Secrets == nil {
		return "", false
	}
	return connectionDialer.environment.Secrets.Secret(name)
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}
