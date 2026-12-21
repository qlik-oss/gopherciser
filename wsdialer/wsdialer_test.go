package wsdialer

import (
	"bufio"
	"bytes"
	"crypto/sha1"
	"encoding/base64"
	"net"
	"net/http"
	neturl "net/url"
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
	served := make(chan error, 1)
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
		time.Sleep(time.Second)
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
}

// acceptKey is the Sec-WebSocket-Accept value RFC 6455 section 4.2.2 derives from the client's key.
func acceptKey(key string) string {
	digest := sha1.Sum([]byte(key + "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"))
	return base64.StdEncoding.EncodeToString(digest[:])
}
