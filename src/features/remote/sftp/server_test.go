package sftp

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"strconv"
	"sync"
	"testing"
	"time"

	pkgsftp "github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"

	"shuttle/src/domain"
	"shuttle/src/features/remote"
)

const (
	testUser       = "tester"
	testPassword   = "secret"
	testTimeout    = 5 * time.Second
	directTCPIP    = "direct-tcpip"
	sftpSubsystem  = "sftp"
	testPromptCode = "123456"
)

// serverOptions choose how the test server signs users in.
type serverOptions struct {
	// password enables password sign-in with this password.
	password string
	// authorizedKey enables public key sign-in for this key.
	authorizedKey ssh.PublicKey
	// codeQuestion enables keyboard-interactive with this question, which
	// testPromptCode answers.
	codeQuestion string
	// hostKey is the key of the server; a new one when nil.
	hostKey ssh.Signer
	// forward lets clients open direct-tcpip channels, as a jump host.
	forward bool
}

// testServer is an SSH server with the SFTP subsystem, on 127.0.0.1.
type testServer struct {
	port    int
	root    string
	hostKey ssh.Signer
}

func newHostKey(t *testing.T) ssh.Signer {
	t.Helper()
	_, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(private)
	if err != nil {
		t.Fatal(err)
	}
	return signer
}

// startServer serves SFTP rooted in a temporary folder until the test ends.
func startServer(t *testing.T, options serverOptions) *testServer {
	t.Helper()
	if options.hostKey == nil {
		options.hostKey = newHostKey(t)
	}
	configuration := &ssh.ServerConfig{}
	if options.password != "" {
		configuration.PasswordCallback = func(_ ssh.ConnMetadata, password []byte) (*ssh.Permissions, error) {
			if string(password) == options.password {
				return nil, nil
			}
			return nil, errors.New("wrong password")
		}
	}
	if options.authorizedKey != nil {
		configuration.PublicKeyCallback = func(_ ssh.ConnMetadata, key ssh.PublicKey) (*ssh.Permissions, error) {
			if string(key.Marshal()) == string(options.authorizedKey.Marshal()) {
				return nil, nil
			}
			return nil, errors.New("unknown key")
		}
	}
	if options.codeQuestion != "" {
		configuration.KeyboardInteractiveCallback = func(_ ssh.ConnMetadata, challenge ssh.KeyboardInteractiveChallenge) (*ssh.Permissions, error) {
			answers, err := challenge("Two-factor", "Open your authenticator", []string{options.codeQuestion}, []bool{true})
			if err != nil {
				return nil, err
			}
			if len(answers) == 1 && answers[0] == testPromptCode {
				return nil, nil
			}
			return nil, errors.New("wrong code")
		}
	}
	configuration.AddHostKey(options.hostKey)

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	server := &testServer{port: listener.Addr().(*net.TCPAddr).Port, root: t.TempDir(), hostKey: options.hostKey}
	var connections sync.WaitGroup
	t.Cleanup(func() {
		listener.Close()
		connections.Wait()
	})
	go func() {
		for {
			connection, err := listener.Accept()
			if err != nil {
				return
			}
			connections.Add(1)
			go func() {
				defer connections.Done()
				server.serve(connection, configuration, options)
			}()
		}
	}()
	return server
}

func (server *testServer) serve(connection net.Conn, configuration *ssh.ServerConfig, options serverOptions) {
	defer connection.Close()
	serverConnection, channels, requests, err := ssh.NewServerConn(connection, configuration)
	if err != nil {
		return
	}
	defer serverConnection.Close()
	go ssh.DiscardRequests(requests)
	for newChannel := range channels {
		switch {
		case newChannel.ChannelType() == "session":
			channel, channelRequests, err := newChannel.Accept()
			if err != nil {
				continue
			}
			go server.serveSession(channel, channelRequests)
		case newChannel.ChannelType() == directTCPIP && options.forward:
			go forward(newChannel)
		default:
			newChannel.Reject(ssh.UnknownChannelType, "not supported")
		}
	}
}

func (server *testServer) serveSession(channel ssh.Channel, requests <-chan *ssh.Request) {
	defer channel.Close()
	for request := range requests {
		if request.Type != "subsystem" || len(request.Payload) < 4 || string(request.Payload[4:]) != sftpSubsystem {
			request.Reply(false, nil)
			continue
		}
		request.Reply(true, nil)
		sftpServer, err := pkgsftp.NewServer(channel, pkgsftp.WithServerWorkingDirectory(server.root))
		if err != nil {
			return
		}
		_ = sftpServer.Serve()
		sftpServer.Close()
		return
	}
}

// forward connects a direct-tcpip channel to the address it names, as an
// SSH server does for ProxyJump.
func forward(newChannel ssh.NewChannel) {
	payload := newChannel.ExtraData()
	host, rest, ok := readString(payload)
	if !ok || len(rest) < 4 {
		newChannel.Reject(ssh.ConnectionFailed, "bad request")
		return
	}
	port := binary.BigEndian.Uint32(rest[:4])
	target, err := net.Dial("tcp", net.JoinHostPort(host, strconv.Itoa(int(port))))
	if err != nil {
		newChannel.Reject(ssh.ConnectionFailed, err.Error())
		return
	}
	channel, requests, err := newChannel.Accept()
	if err != nil {
		target.Close()
		return
	}
	go ssh.DiscardRequests(requests)
	done := make(chan struct{}, 2)
	go func() { io.Copy(channel, target); channel.CloseWrite(); done <- struct{}{} }()
	go func() { io.Copy(target, channel); target.Close(); done <- struct{}{} }()
	<-done
	<-done
	channel.Close()
	target.Close()
}

func readString(data []byte) (string, []byte, bool) {
	if len(data) < 4 {
		return "", nil, false
	}
	length := binary.BigEndian.Uint32(data[:4])
	if uint32(len(data)-4) < length {
		return "", nil, false
	}
	return string(data[4 : 4+length]), data[4+length:], true
}

// scriptedPrompter answers prompts from a function and records them.
type scriptedPrompter struct {
	mutex  sync.Mutex
	asked  []domain.Prompt
	answer func(prompt domain.Prompt) domain.PromptAnswer
}

func (prompter *scriptedPrompter) Ask(_ context.Context, prompt domain.Prompt) (domain.PromptAnswer, error) {
	prompter.mutex.Lock()
	prompter.asked = append(prompter.asked, prompt)
	prompter.mutex.Unlock()
	return prompter.answer(prompt), nil
}

func (prompter *scriptedPrompter) kinds() []string {
	prompter.mutex.Lock()
	defer prompter.mutex.Unlock()
	kinds := []string{}
	for _, prompt := range prompter.asked {
		kinds = append(kinds, prompt.Kind)
	}
	return kinds
}

// trustingPrompter trusts every host key and answers nothing else.
func trustingPrompter() *scriptedPrompter {
	return &scriptedPrompter{answer: func(prompt domain.Prompt) domain.PromptAnswer {
		if prompt.Kind == domain.PromptHostKey {
			return domain.PromptAnswer{Choice: domain.ChoiceTrust}
		}
		return domain.PromptAnswer{Choice: domain.ChoiceCancel}
	}}
}

// testConnection is a password connection to the server.
func (server *testServer) connection() domain.Connection {
	return domain.Connection{
		ID: "target", Name: "target", Protocol: domain.ProtocolSFTP, Host: "127.0.0.1", Port: server.port,
		User: testUser, Authentication: domain.AuthenticationPassword, SFTP: &domain.SFTPOptions{},
	}
}

// testEnvironment is an interactive environment with a temporary home, no
// agent and the given secrets.
func testEnvironment(t *testing.T, home string, prompter remote.Prompter, secrets remote.MemorySecrets) remote.Environment {
	t.Helper()
	t.Setenv("SSH_AUTH_SOCK", "")
	if secrets == nil {
		secrets = remote.MemorySecrets{}
	}
	return remote.Environment{
		SessionID: "session", Secrets: secrets, Prompts: prompter, Log: remote.DiscardLogger{},
		HomeDirectory: home, Interactive: true, Timeout: testTimeout,
	}
}

// dial connects and closes the file system when the test ends.
func dial(t *testing.T, connection domain.Connection, environment remote.Environment) remote.FileSystem {
	t.Helper()
	fileSystem, err := Dial(context.Background(), connection, environment)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	t.Cleanup(func() { fileSystem.Close() })
	return fileSystem
}
