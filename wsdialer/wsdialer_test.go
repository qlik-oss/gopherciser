package wsdialer

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha1"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	neturl "net/url"
	"sync/atomic"
	"testing"
	"time"

	gobwas "github.com/gobwas/ws"
)

// TestReadFrameSentWithHandshake makes sure a frame sent in the same TCP write as the handshake
// response, as a proxy in front of the engine may deliver OnConnected, is not lost.
func TestReadFrameSentWithHandshake(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = listener.Close() }()

	firstFrame := []byte(`{"jsonrpc":"2.0","method":"OnConnected","params":{"qSessionState":"SESSION_CREATED"}}`)
	secondFrame := []byte(`{"jsonrpc":"2.0","id":1,"result":{}}`)
	served := make(chan error, 1)
	next := make(chan struct{})
	done := make(chan struct{})
	defer close(done)
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			served <- err
			return
		}
		defer func() { _ = conn.Close() }()
		request, err := http.ReadRequest(bufio.NewReader(conn))
		if err != nil {
			served <- err
			return
		}
		var response bytes.Buffer
		response.WriteString("HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\n")
		response.WriteString("Sec-WebSocket-Accept: " + acceptKey(request.Header.Get("Sec-WebSocket-Key")) + "\r\n\r\n")
		if err := gobwas.WriteFrame(&response, gobwas.NewTextFrame(firstFrame)); err != nil {
			served <- err
			return
		}
		_, err = conn.Write(response.Bytes()) // handshake response and first frame in one write
		served <- err
		select {
		case <-next: // second frame in its own write, after the handshake buffer is drained
			_ = gobwas.WriteFrame(conn, gobwas.NewTextFrame(secondFrame))
		case <-done:
			return
		}
		<-done
	}()

	url, err := neturl.Parse("ws://" + listener.Addr().String() + "/app/test")
	if err != nil {
		t.Fatal(err)
	}
	dialer, err := New(url, http.Header{}, nil, 5*time.Second, false, "test", 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := dialer.Dial(t.Context()); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = dialer.Close() }()
	if err := <-served; err != nil {
		t.Fatal(err)
	}

	if err := dialer.SetReadDeadline(time.Now().Add(2 * time.Second)); err != nil {
		t.Fatal(err)
	}
	length, message, err := dialer.ReadMessage()
	if err != nil {
		t.Fatalf("first frame lost: %v", err)
	}
	if length != len(firstFrame) || !bytes.Equal(message, firstFrame) {
		t.Errorf("unexpected first frame length<%d> message<%s>", length, message)
	}

	close(next)
	length, message, err = dialer.ReadMessage()
	if err != nil {
		t.Fatalf("second frame lost: %v", err)
	}
	if length != len(secondFrame) || !bytes.Equal(message, secondFrame) {
		t.Errorf("unexpected second frame length<%d> message<%s>", length, message)
	}
	if conn, ok := dialer.Conn.(*bufferedConn); !ok || conn.reader != nil {
		t.Errorf("handshake buffer not released after it was drained: conn<%T>", dialer.Conn)
	}
}

// TestHandshakeRefusalKeepsStatusRetryAfterAndBody makes sure a refused upgrade reports why, not only its status.
func TestHandshakeRefusalKeepsStatusRetryAfterAndBody(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = listener.Close() }()

	body := `{"error":{"code":503,"message":"no capacity for the session now: try again in 5 s","status":"UNAVAILABLE"}}`
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer func() { _ = conn.Close() }()
		if _, err := http.ReadRequest(bufio.NewReader(conn)); err != nil {
			return
		}
		_, _ = fmt.Fprintf(conn, "HTTP/1.1 503 Service Unavailable\r\nRetry-After: 5\r\nContent-Type: application/json\r\nContent-Length: %d\r\n\r\n%s", len(body), body)
	}()

	url, err := neturl.Parse("ws://" + listener.Addr().String() + "/app/test")
	if err != nil {
		t.Fatal(err)
	}
	dialer, err := New(url, http.Header{}, nil, 5*time.Second, false, "test", 0)
	if err != nil {
		t.Fatal(err)
	}
	err = dialer.Dial(t.Context())

	var refusal *HandshakeStatusError
	if !errors.As(err, &refusal) {
		t.Fatalf("expected a HandshakeStatusError, got %v", err)
	}
	if refusal.Status != http.StatusServiceUnavailable || refusal.RetryAfter != "5" || refusal.Body != body {
		t.Errorf("unexpected refusal status<%d> retry-after<%s> body<%s>", refusal.Status, refusal.RetryAfter, refusal.Body)
	}
	var status gobwas.StatusError
	if !errors.As(err, &status) || int(status) != http.StatusServiceUnavailable {
		t.Errorf("expected the gobwas.StatusError 503 to stay reachable, got %v", err)
	}
}

// TestHandshakeRefusalWithoutLengthDoesNotStall makes sure a refusal whose body has no declared end
// is reported at once when the server keeps the connection open, not after the dial timeout.
func TestHandshakeRefusalWithoutLengthDoesNotStall(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = listener.Close() }()

	done := make(chan struct{})
	defer close(done)
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer func() { _ = conn.Close() }()
		if _, err := http.ReadRequest(bufio.NewReader(conn)); err != nil {
			return
		}
		_, _ = fmt.Fprint(conn, "HTTP/1.1 503 Service Unavailable\r\nRetry-After: 5\r\n\r\nbusy")
		<-done // keep the connection open
	}()

	url, err := neturl.Parse("ws://" + listener.Addr().String() + "/app/test")
	if err != nil {
		t.Fatal(err)
	}
	dialer, err := New(url, http.Header{}, nil, 5*time.Second, false, "test", 0)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	err = dialer.Dial(ctx)
	if ctx.Err() != nil {
		t.Fatal("dial stalled until timeout reading the refusal's body")
	}

	var refusal *HandshakeStatusError
	if !errors.As(err, &refusal) {
		t.Fatalf("expected a HandshakeStatusError, got %v", err)
	}
	if refusal.Status != http.StatusServiceUnavailable || refusal.RetryAfter != "5" {
		t.Errorf("unexpected refusal status<%d> retry-after<%s>", refusal.Status, refusal.RetryAfter)
	}
}

// TestReconnectStopsAfterSuccessfulDial makes sure the rest of the backoff list is not dialed once
// reconnected, and that the replaced connection is closed.
func TestReconnectStopsAfterSuccessfulDial(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = listener.Close() }()

	var upgrades atomic.Int32
	done := make(chan struct{})
	defer close(done)
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			count := upgrades.Add(1)
			go func() {
				defer func() { _ = conn.Close() }()
				if _, err := gobwas.Upgrade(conn); err != nil || count == 1 {
					return // drop the first connection
				}
				<-done
			}()
		}
	}()

	url, err := neturl.Parse("ws://" + listener.Addr().String() + "/app/test")
	if err != nil {
		t.Fatal(err)
	}
	dialer, err := New(url, http.Header{}, nil, 5*time.Second, false, "test", 0)
	if err != nil {
		t.Fatal(err)
	}
	var dialed []*closeCountingConn
	netDial := dialer.NetDial
	dialer.NetDial = func(ctx context.Context, network, addr string) (net.Conn, error) {
		conn, err := netDial(ctx, network, addr)
		if err != nil {
			return nil, err
		}
		dialed = append(dialed, &closeCountingConn{Conn: conn})
		return dialed[len(dialed)-1], nil
	}
	var attempts int
	var reconnectErr error
	dialer.Reconnect = ReConnectSettings{
		AutoReconnect: true,
		Backoff:       []float64{0, 0, 0, 0, 0},
		OnReconnectDone: func(err error, a int, _ time.Duration) {
			reconnectErr, attempts = err, a
		},
	}
	if err := dialer.Dial(t.Context()); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = dialer.Close() }()

	if _, _, err := dialer.ReadMessage(); err != nil {
		t.Fatalf("reconnect failed: %v", err)
	}
	if reconnectErr != nil || attempts != 1 {
		t.Errorf("unexpected reconnect result err<%v> attempts<%d>", reconnectErr, attempts)
	}
	if count := upgrades.Load(); count != 2 {
		t.Errorf("expected one dial and one redial, got %d upgrades", count)
	}

	if len(dialed) != 2 || dialed[0].closes != 1 || dialed[1].closes != 0 {
		t.Fatalf("expected only the replaced connection of two to be closed, got %d dialed, first closed %d times", len(dialed), dialed[0].closes)
	}
	if err := dialer.Close(); err != nil {
		t.Error(err)
	}
	for i, conn := range dialed {
		if conn.closes != 1 {
			t.Errorf("connection %d closed %d times", i, conn.closes)
		}
	}
}

type closeCountingConn struct {
	net.Conn
	closes int
}

func (conn *closeCountingConn) Close() error {
	conn.closes++
	return conn.Conn.Close()
}

// acceptKey is the Sec-WebSocket-Accept value RFC 6455 section 4.2.2 derives from the client's key.
func acceptKey(key string) string {
	digest := sha1.Sum([]byte(key + "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"))
	return base64.StdEncoding.EncodeToString(digest[:])
}

// TestCloseWhileReconnecting makes sure Close can run while the reader goroutine redials, and that no
// connection stays open afterwards.
func TestCloseWhileReconnecting(t *testing.T) {
	redialing := make(chan struct{})
	url, open := reconnectServer(t, func(count int32) bool {
		if count == 1 {
			return false
		}
		close(redialing)
		// no channel to the test here: it would order Close before the redial and hide a race
		time.Sleep(50 * time.Millisecond)
		return true
	})
	dialer, read := startReconnectingReader(t, url)

	<-redialing
	if err := dialer.Close(); err != nil {
		t.Error(err)
	}

	if err := <-read; err == nil {
		t.Error("expected reconnect to fail on a closed dialer")
	}
	expectNoOpenConnections(t, open)
}

// reconnectServer upgrades connections and keeps those for which keep returns true until the client
// closes them. keep gets the connection's ordinal and is called before the handshake is answered.
func reconnectServer(t *testing.T, keep func(count int32) bool) (*neturl.URL, *atomic.Int32) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })

	var accepted, open atomic.Int32
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			open.Add(1)
			go func() {
				defer open.Add(-1)
				defer func() { _ = conn.Close() }()
				kept := false
				upgrader := gobwas.Upgrader{OnBeforeUpgrade: func() (gobwas.HandshakeHeader, error) {
					kept = keep(accepted.Add(1))
					return nil, nil
				}}
				if _, err := upgrader.Upgrade(conn); err == nil && kept {
					_, _ = io.Copy(io.Discard, conn)
				}
			}()
		}
	}()

	url, err := neturl.Parse("ws://" + listener.Addr().String() + "/app/test")
	if err != nil {
		t.Fatal(err)
	}
	return url, &open
}

// startReconnectingReader dials with AutoReconnect on and reads until an error, which is sent on the
// returned channel. A reconnect reported as successful on a closed dialer is sent as nil.
func startReconnectingReader(t *testing.T, url *neturl.URL) (*WsDialer, <-chan error) {
	dialer, err := New(url, http.Header{}, nil, 5*time.Second, false, "test", 0)
	if err != nil {
		t.Fatal(err)
	}
	dialer.Reconnect = ReConnectSettings{AutoReconnect: true, Backoff: []float64{0.001, 0.001, 0.001}}
	if err := dialer.Dial(t.Context()); err != nil {
		t.Fatal(err)
	}
	read := make(chan error, 1)
	go func() {
		for {
			_, _, err := dialer.ReadMessage()
			if err != nil || dialer.IsClosed() {
				read <- err
				return
			}
		}
	}()
	return dialer, read
}

func expectNoOpenConnections(t *testing.T, open *atomic.Int32) {
	t.Helper()
	for deadline := time.Now().Add(2 * time.Second); open.Load() != 0; time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("%d connections still open after Close", open.Load())
		}
	}
}
