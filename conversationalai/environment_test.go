package conversationalai

import (
	"net/url"
	"strings"
	"testing"
)

func TestBuildWSURL(t *testing.T) {
	q := url.Values{"agent_id": {"agent_1"}}

	tests := []struct {
		name, baseURL, want string
	}{
		{"empty is production", "", "wss://api.elevenlabs.io/v1/convai/conversation?agent_id=agent_1"},
		{"production", BaseURLProduction, "wss://api.elevenlabs.io/v1/convai/conversation?agent_id=agent_1"},
		{"us", BaseURLProductionUS, "wss://api.us.elevenlabs.io/v1/convai/conversation?agent_id=agent_1"},
		{"eu", BaseURLProductionEU, "wss://api.eu.residency.elevenlabs.io/v1/convai/conversation?agent_id=agent_1"},
		{"india", BaseURLProductionIndia, "wss://api.in.residency.elevenlabs.io/v1/convai/conversation?agent_id=agent_1"},
		{"singapore", BaseURLProductionSingapore, "wss://api.sg.residency.elevenlabs.io/v1/convai/conversation?agent_id=agent_1"},
		{"http becomes ws", "http://localhost:8080", "ws://localhost:8080/v1/convai/conversation?agent_id=agent_1"},
		{"wss kept", "wss://edge.example.invalid", "wss://edge.example.invalid/v1/convai/conversation?agent_id=agent_1"},
		{"scheme is case-insensitive", "HTTPS://api.elevenlabs.io", "wss://api.elevenlabs.io/v1/convai/conversation?agent_id=agent_1"},
		{"proxy path kept", "https://proxy.example.invalid/elevenlabs", "wss://proxy.example.invalid/elevenlabs/v1/convai/conversation?agent_id=agent_1"},
		{"trailing slash", "https://proxy.example.invalid/elevenlabs/", "wss://proxy.example.invalid/elevenlabs/v1/convai/conversation?agent_id=agent_1"},
		{"escaped proxy path kept", "https://proxy.example.invalid/a%2Fb", "wss://proxy.example.invalid/a%2Fb/v1/convai/conversation?agent_id=agent_1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := buildWSURL(tt.baseURL, conversationPath, q)
			if err != nil {
				t.Fatalf("buildWSURL(%q): %v", tt.baseURL, err)
			}
			if got != tt.want {
				t.Errorf("buildWSURL(%q)\n got  %s\n want %s", tt.baseURL, got, tt.want)
			}
		})
	}
}

func TestBuildWSURLRejectsBadBaseURLs(t *testing.T) {
	for _, base := range []string{
		"api.elevenlabs.io",             // no scheme
		"ftp://api.elevenlabs.io",       // wrong scheme
		"https://",                      // no host
		"https://api.elevenlabs.io?x=1", // query would be thrown away
		"https://api.elevenlabs.io#x",   // fragment would be thrown away
		"https://api.elevenlabs.io/%zz", // unparseable
	} {
		t.Run(base, func(t *testing.T) {
			got, err := buildWSURL(base, conversationPath, nil)
			if err == nil {
				t.Fatalf("buildWSURL(%q) = %q, want an error", base, got)
			}
			if !strings.Contains(err.Error(), "invalid base URL") {
				t.Errorf("error %q does not say the base URL is invalid", err)
			}
		})
	}
}

func TestGetWSSUrlEncodesQuery(t *testing.T) {
	c := NewConversation("agent 1&admin=true", "", nil, nil, Callbacks{}, &ConversationConfig{
		Environment: "staging env",
	})
	got, err := c.getWSSUrl()
	if err != nil {
		t.Fatal(err)
	}

	u, err := url.Parse(got)
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	if q.Get("agent_id") != "agent 1&admin=true" {
		t.Errorf("agent_id = %q, want the agent ID unchanged", q.Get("agent_id"))
	}
	if q.Has("admin") {
		t.Errorf("an agent ID containing & added a query parameter: %s", got)
	}
	if q.Get("environment") != "staging env" {
		t.Errorf("environment = %q, want %q", q.Get("environment"), "staging env")
	}
}

func TestGetWSSUrlOmitsEmptyEnvironment(t *testing.T) {
	c := NewConversation("agent_1", "", nil, nil, Callbacks{}, nil)
	got, err := c.getWSSUrl()
	if err != nil {
		t.Fatal(err)
	}
	if want := "wss://api.elevenlabs.io/v1/convai/conversation?agent_id=agent_1"; got != want {
		t.Errorf("getWSSUrl() = %s, want %s", got, want)
	}
}
