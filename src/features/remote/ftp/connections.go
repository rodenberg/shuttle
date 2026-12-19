package ftp

import (
	"context"
	"crypto/tls"
	"net"
	"shuttle/src/features/remote"
	"sync"
	"time"
)

// connectionDialer opens the control connection and every data connection
// of one FTP connection. The library dials the control connection first,
// then one data connection per transfer.
//
// The library opens TLS data connections lazily: the handshake starts with
// the first read or write, after the server answered the command. A server
// that runs the handshake before it answers (ftpserverlib does at times)
// then waits for the client while the client waits for the answer. This
// dialer starts the handshake of each data connection at once, in the
// background, so both orders work: the ClientHello is on its way whether
// the server reads it before or after its answer.
type connectionDialer struct {
	ctx       context.Context
	timeout   time.Duration
	tlsConfig *tls.Config
	// implicit wraps the control connection in TLS from its first byte.
	implicit bool
	// protectData wraps data connections in TLS (PROT P).
	protectData bool
	// environment opens the connections, through the proxy when one is set.
	environment remote.Environment

	mutex         sync.Mutex
	controlDialed bool
}

func (dialer *connectionDialer) dial(network string, address string) (net.Conn, error) {
	dialer.mutex.Lock()
	control := !dialer.controlDialed
	dialer.controlDialed = true
	dialer.mutex.Unlock()

	if control {
		connection, err := dialer.environment.DialNetwork(dialer.ctx, network, address, dialer.timeout)
		if err != nil || !dialer.implicit {
			return connection, err
		}
		protected := tls.Client(connection, dialer.tlsConfig)
		if err := protected.HandshakeContext(dialer.ctx); err != nil {
			connection.Close()
			return nil, err
		}
		return protected, nil
	}

	connection, err := dialer.environment.DialNetwork(context.Background(), network, address, dialer.timeout)
	if err != nil || !dialer.protectData {
		return connection, err
	}
	protected := tls.Client(connection, dialer.tlsConfig)
	go func() {
		handshakeContext, cancel := context.WithTimeout(context.Background(), dialer.timeout)
		defer cancel()
		// A failure is kept by the connection and returned by its first
		// read or write.
		_ = protected.HandshakeContext(handshakeContext)
	}()
	return protected, nil
}
