package conversationalai

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

// handshake is what the test server saw when StartSession connected.
type handshake struct {
	path, query string
	header      http.Header
	init        map[string]any
}

// newTestServer starts a WebSocket server that records the handshake and the
// first message (the initiation data), then holds the connection open until
// the client closes it. The returned channel receives one handshake.
func newTestServer(t *testing.T) (*httptest.Server, <-chan handshake) {
	t.Helper()
	got := make(chan handshake, 1)
	upgrader := websocket.Upgrader{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			t.Errorf("upgrade: %v", err)
			return
		}
		defer conn.Close()

		h := handshake{path: r.URL.Path, query: r.URL.RawQuery, header: r.Header.Clone()}
		if err := conn.ReadJSON(&h.init); err != nil {
			t.Errorf("reading initiation data: %v", err)
		}
		got <- h

		for {
			if _, _, err := conn.ReadMessage(); err != nil {
				return
			}
		}
	}))
	t.Cleanup(srv.Close)
	return srv, got
}

func receive(t *testing.T, ch <-chan handshake) handshake {
	t.Helper()
	select {
	case h := <-ch:
		return h
	case <-time.After(5 * time.Second):
		t.Fatal("the server never received a connection")
		return handshake{}
	}
}

func TestStartSessionConnectsToBaseURL(t *testing.T) {
	srv, got := newTestServer(t)

	c := NewConversation("agent_1", "secret-key", nil, nil, Callbacks{}, &ConversationConfig{
		BaseURL:     srv.URL + "/proxy/", // http://127.0.0.1:port/proxy/
		Environment: "staging",
		Headers: http.Header{
			"X-Proxy-Token": {"proxy-token"},
			"xi-api-key":    {"must-not-be-sent"}, // non-canonical on purpose
		},
	})
	if err := c.StartSession(); err != nil {
		t.Fatalf("StartSession: %v", err)
	}
	defer c.EndSession()

	h := receive(t, got)
	if h.path != "/proxy/v1/convai/conversation" {
		t.Errorf("path = %q, want /proxy/v1/convai/conversation", h.path)
	}
	if h.query != "agent_id=agent_1&environment=staging" {
		t.Errorf("query = %q", h.query)
	}
	if v := h.header.Get("X-Proxy-Token"); v != "proxy-token" {
		t.Errorf("X-Proxy-Token = %q, want the configured header", v)
	}
	if v := h.header.Values("Xi-Api-Key"); len(v) != 1 || v[0] != "secret-key" {
		t.Errorf("xi-api-key = %q, want only the API key passed to NewConversation", v)
	}
	if h.init["type"] != "conversation_initiation_client_data" {
		t.Errorf("first message type = %v, want conversation_initiation_client_data", h.init["type"])
	}
}

func TestStartSessionDoesNotModifyHeaders(t *testing.T) {
	srv, got := newTestServer(t)

	headers := http.Header{"X-Proxy-Token": {"proxy-token"}}
	c := NewConversation("agent_1", "secret-key", nil, nil, Callbacks{}, &ConversationConfig{
		BaseURL: srv.URL,
		Headers: headers,
	})
	if err := c.StartSession(); err != nil {
		t.Fatalf("StartSession: %v", err)
	}
	defer c.EndSession()
	receive(t, got)

	if len(headers) != 1 || headers.Get("Xi-Api-Key") != "" {
		t.Errorf("StartSession changed the caller's headers: %v", headers)
	}
}

func TestStartSessionUsesConfiguredDialer(t *testing.T) {
	srv, got := newTestServer(t)

	var dials atomic.Int32
	dialer := &websocket.Dialer{
		NetDialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			dials.Add(1)
			return (&net.Dialer{}).DialContext(ctx, network, addr)
		},
	}
	c := NewConversation("agent_1", "", nil, nil, Callbacks{}, &ConversationConfig{
		BaseURL:          srv.URL,
		Dialer:           dialer,
		HandshakeTimeout: 3 * time.Second,
	})
	if err := c.StartSession(); err != nil {
		t.Fatalf("StartSession: %v", err)
	}
	defer c.EndSession()
	receive(t, got)

	if n := dials.Load(); n != 1 {
		t.Errorf("configured dialer was used %d times, want 1", n)
	}
	if dialer.HandshakeTimeout != 0 {
		t.Errorf("StartSession modified the caller's dialer: HandshakeTimeout = %v", dialer.HandshakeTimeout)
	}
}

func TestStartSessionHandshakeTimeout(t *testing.T) {
	// A server that accepts the TCP connection and never answers the upgrade.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			defer conn.Close()
		}
	}()

	defaultTimeout := websocket.DefaultDialer.HandshakeTimeout
	c := NewConversation("agent_1", "", nil, nil, Callbacks{}, &ConversationConfig{
		BaseURL:          "http://" + ln.Addr().String(),
		HandshakeTimeout: 200 * time.Millisecond,
	})

	start := time.Now()
	err = c.StartSession()
	elapsed := time.Since(start)

	if err == nil {
		c.EndSession()
		t.Fatal("StartSession succeeded against a server that never answers")
	}
	if elapsed > 3*time.Second {
		t.Errorf("StartSession took %v, want it to give up after about 200ms", elapsed)
	}
	if websocket.DefaultDialer.HandshakeTimeout != defaultTimeout {
		t.Errorf("StartSession modified websocket.DefaultDialer")
	}
}

func TestStartSessionRejectsInvalidBaseURL(t *testing.T) {
	c := NewConversation("agent_1", "", nil, nil, Callbacks{}, &ConversationConfig{
		BaseURL: "ftp://api.elevenlabs.io",
	})
	err := c.StartSession()
	if err == nil {
		c.EndSession()
		t.Fatal("StartSession accepted an ftp base URL")
	}
	if !strings.Contains(err.Error(), "invalid base URL") {
		t.Errorf("error = %q, want it to name the invalid base URL", err)
	}
}
