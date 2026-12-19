// Package proxydial opens network connections through the proxy of the
// settings: none, the system's (from the environment), SOCKS5 or an HTTP
// proxy with CONNECT.
package proxydial

import (
	"bufio"
	"context"
	"encoding/base64"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"golang.org/x/net/proxy"
)

// Proxy kinds.
const (
	KindNone   = "none"
	KindSystem = "system"
	KindSOCKS5 = "socks5"
	KindHTTP   = "http"
)

// Settings describe a proxy.
type Settings struct {
	Kind     string
	Host     string
	Port     int
	User     string
	Password string
}

// DialFunc opens a connection.
type DialFunc func(ctx context.Context, network string, address string) (net.Conn, error)

// New returns the dial function of the settings, nil for a direct
// connection.
func New(settings Settings, timeout time.Duration) (DialFunc, error) {
	direct := &net.Dialer{Timeout: timeout}
	switch settings.Kind {
	case "", KindNone:
		return nil, nil
	case KindSystem:
		return systemDialer(direct, timeout), nil
	case KindSOCKS5, KindHTTP:
		if settings.Host == "" || settings.Port <= 0 {
			return nil, fmt.Errorf("the proxy needs a host and a port")
		}
		return dialerFor(settings.Kind, net.JoinHostPort(settings.Host, strconv.Itoa(settings.Port)), settings.User, settings.Password, direct, timeout)
	}
	return nil, fmt.Errorf("unknown proxy kind %q", settings.Kind)
}

func dialerFor(kind string, address string, user string, password string, direct *net.Dialer, timeout time.Duration) (DialFunc, error) {
	if kind == KindSOCKS5 {
		var authentication *proxy.Auth
		if user != "" {
			authentication = &proxy.Auth{User: user, Password: password}
		}
		socks, err := proxy.SOCKS5("tcp", address, authentication, direct)
		if err != nil {
			return nil, fmt.Errorf("configuring the SOCKS5 proxy: %w", err)
		}
		contextDialer, canUseContext := socks.(proxy.ContextDialer)
		return func(ctx context.Context, network string, target string) (net.Conn, error) {
			if canUseContext {
				return contextDialer.DialContext(ctx, network, target)
			}
			return socks.Dial(network, target)
		}, nil
	}
	return func(ctx context.Context, _ string, target string) (net.Conn, error) {
		return connectThrough(ctx, direct, address, target, user, password, timeout)
	}, nil
}

// systemDialer reads HTTPS_PROXY, ALL_PROXY and NO_PROXY for each target.
func systemDialer(direct *net.Dialer, timeout time.Duration) DialFunc {
	return func(ctx context.Context, network string, target string) (net.Conn, error) {
		host, _, _ := net.SplitHostPort(target)
		request := &http.Request{URL: &url.URL{Scheme: "https", Host: host}}
		proxyAddress, err := http.ProxyFromEnvironment(request)
		if err != nil || proxyAddress == nil {
			return direct.DialContext(ctx, network, target)
		}
		password, _ := proxyAddress.User.Password()
		kind := KindHTTP
		if proxyAddress.Scheme == "socks5" || proxyAddress.Scheme == "socks5h" {
			kind = KindSOCKS5
		}
		dial, err := dialerFor(kind, proxyAddress.Host, proxyAddress.User.Username(), password, direct, timeout)
		if err != nil {
			return nil, err
		}
		return dial(ctx, network, target)
	}
}

// connectThrough opens a tunnel with HTTP CONNECT.
func connectThrough(ctx context.Context, direct *net.Dialer, proxyAddress string, target string, user string, password string, timeout time.Duration) (net.Conn, error) {
	connection, err := direct.DialContext(ctx, "tcp", proxyAddress)
	if err != nil {
		return nil, fmt.Errorf("reaching the proxy %s: %w", proxyAddress, err)
	}
	if deadline, hasDeadline := ctx.Deadline(); hasDeadline {
		_ = connection.SetDeadline(deadline)
	} else if timeout > 0 {
		_ = connection.SetDeadline(time.Now().Add(timeout))
	}
	request := "CONNECT " + target + " HTTP/1.1\r\nHost: " + target + "\r\n"
	if user != "" {
		request += "Proxy-Authorization: Basic " + base64.StdEncoding.EncodeToString([]byte(user+":"+password)) + "\r\n"
	}
	if _, err := connection.Write([]byte(request + "\r\n")); err != nil {
		connection.Close()
		return nil, fmt.Errorf("asking the proxy for %s: %w", target, err)
	}
	reader := bufio.NewReader(connection)
	response, err := http.ReadResponse(reader, &http.Request{Method: http.MethodConnect})
	if err != nil {
		connection.Close()
		return nil, fmt.Errorf("reading the answer of the proxy: %w", err)
	}
	response.Body.Close()
	if response.StatusCode != http.StatusOK {
		connection.Close()
		return nil, fmt.Errorf("the proxy refused %s: %s", target, response.Status)
	}
	_ = connection.SetDeadline(time.Time{})
	if reader.Buffered() > 0 {
		return &bufferedConnection{Conn: connection, reader: reader}, nil
	}
	return connection, nil
}

// bufferedConnection returns what the proxy sent along with its answer.
type bufferedConnection struct {
	net.Conn
	reader *bufio.Reader
}

func (connection *bufferedConnection) Read(buffer []byte) (int, error) {
	return connection.reader.Read(buffer)
}
