package proxydial

import (
	"bufio"
	"context"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"
)

// echoServer answers each connection with what it receives.
func echoServer(t *testing.T) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	go func() {
		for {
			connection, err := listener.Accept()
			if err != nil {
				return
			}
			go func() { defer connection.Close(); _, _ = io.Copy(connection, connection) }()
		}
	}()
	return listener.Addr().String()
}

// connectProxy is a tiny HTTP CONNECT proxy that checks the credentials.
func connectProxy(t *testing.T, expectedAuthorization string) (string, int) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	go func() {
		for {
			client, err := listener.Accept()
			if err != nil {
				return
			}
			go func() {
				defer client.Close()
				request, err := http.ReadRequest(bufio.NewReader(client))
				if err != nil {
					return
				}
				if request.Header.Get("Proxy-Authorization") != expectedAuthorization {
					_, _ = client.Write([]byte("HTTP/1.1 407 Proxy Authentication Required\r\n\r\n"))
					return
				}
				upstream, err := net.Dial("tcp", request.Host)
				if err != nil {
					_, _ = client.Write([]byte("HTTP/1.1 502 Bad Gateway\r\n\r\n"))
					return
				}
				defer upstream.Close()
				_, _ = client.Write([]byte("HTTP/1.1 200 Connection established\r\n\r\n"))
				go func() { _, _ = io.Copy(upstream, client) }()
				_, _ = io.Copy(client, upstream)
			}()
		}
	}()
	address := listener.Addr().(*net.TCPAddr)
	return address.IP.String(), address.Port
}

func roundTrip(t *testing.T, dial DialFunc, target string) error {
	t.Helper()
	connection, err := dial(context.Background(), "tcp", target)
	if err != nil {
		return err
	}
	defer connection.Close()
	if _, err := connection.Write([]byte("ping")); err != nil {
		return err
	}
	answer := make([]byte, 4)
	if _, err := io.ReadFull(connection, answer); err != nil {
		return err
	}
	if string(answer) != "ping" {
		t.Fatalf("echo gave %q", answer)
	}
	return nil
}

func TestNoneIsDirect(t *testing.T) {
	dial, err := New(Settings{Kind: KindNone}, time.Second)
	if err != nil || dial != nil {
		t.Fatalf("none gave %v, %v", dial, err)
	}
}

func TestHTTPConnectWithCredentials(t *testing.T) {
	target := echoServer(t)
	host, port := connectProxy(t, "Basic dXNlcjpwYXNz")
	dial, err := New(Settings{Kind: KindHTTP, Host: host, Port: port, User: "user", Password: "pass"}, 2*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if err := roundTrip(t, dial, target); err != nil {
		t.Fatal(err)
	}
	wrong, _ := New(Settings{Kind: KindHTTP, Host: host, Port: port, User: "user", Password: "wrong"}, 2*time.Second)
	if err := roundTrip(t, wrong, target); err == nil || !strings.Contains(err.Error(), "407") {
		t.Fatalf("wrong credentials gave %v", err)
	}
}

func TestInvalidSettings(t *testing.T) {
	if _, err := New(Settings{Kind: KindSOCKS5}, time.Second); err == nil {
		t.Fatal("a proxy without a host is refused")
	}
	if _, err := New(Settings{Kind: "ftp"}, time.Second); err == nil {
		t.Fatal("an unknown kind is refused")
	}
}

func TestSystemFallsBackToDirect(t *testing.T) {
	t.Setenv("HTTPS_PROXY", "")
	t.Setenv("ALL_PROXY", "")
	target := echoServer(t)
	dial, _ := New(Settings{Kind: KindSystem}, time.Second)
	if err := roundTrip(t, dial, target); err != nil {
		t.Fatal(err)
	}
}
