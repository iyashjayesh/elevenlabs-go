package conversationalai

import (
	"fmt"
	"net/url"
	"strings"
)

// Base URLs of the ElevenLabs API, matching ElevenLabsEnvironment in the
// official Python SDK. Pass one as ConversationConfig.BaseURL to use a
// regional or data-residency host; BaseURLProduction is the default.
const (
	BaseURLProduction          = "https://api.elevenlabs.io"
	BaseURLProductionUS        = "https://api.us.elevenlabs.io"
	BaseURLProductionEU        = "https://api.eu.residency.elevenlabs.io"
	BaseURLProductionIndia     = "https://api.in.residency.elevenlabs.io"
	BaseURLProductionSingapore = "https://api.sg.residency.elevenlabs.io"
)

// conversationPath is where the conversation WebSocket lives, below the base URL.
const conversationPath = "/v1/convai/conversation"

// wsSchemes maps each accepted base URL scheme to the WebSocket scheme it
// is dialled with. ws and wss are accepted as-is.
var wsSchemes = map[string]string{
	"https": "wss",
	"http":  "ws",
	"wss":   "wss",
	"ws":    "ws",
}

// buildWSURL derives the WebSocket URL for path from an HTTP(S) base URL,
// the way the Python SDK's build_ws_url does: https becomes wss and http
// becomes ws, any path on the base URL (a proxy prefix, say) is kept, and
// the query is percent-encoded. An empty baseURL means BaseURLProduction.
func buildWSURL(baseURL, path string, query url.Values) (string, error) {
	if baseURL == "" {
		baseURL = BaseURLProduction
	}

	u, err := url.Parse(baseURL)
	if err != nil {
		return "", fmt.Errorf("invalid base URL %q: %w", baseURL, err)
	}
	scheme, ok := wsSchemes[strings.ToLower(u.Scheme)]
	if !ok {
		return "", fmt.Errorf("invalid base URL %q: scheme must be https, http, wss or ws", baseURL)
	}
	if u.Host == "" {
		return "", fmt.Errorf("invalid base URL %q: no host", baseURL)
	}
	if u.RawQuery != "" || u.Fragment != "" {
		return "", fmt.Errorf("invalid base URL %q: must not have a query or fragment", baseURL)
	}

	u = u.JoinPath(path)
	u.Scheme = scheme
	u.RawQuery = query.Encode()
	return u.String(), nil
}
