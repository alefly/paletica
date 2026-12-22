package web

import (
	"net/http"
	"strings"
)

// statsStubMethod matches only the two endpoints requested for the stats mock.
// Player IDs are opaque: UUIDs and Android-derived IDs are both acknowledged.
func statsStubMethod(path string) string {
	if path == "/v1/events" {
		return http.MethodPost
	}
	const prefix = "/v1/players/"
	if strings.HasPrefix(path, prefix) {
		id := strings.TrimPrefix(path, prefix)
		if id != "" && !strings.Contains(id, "/") {
			return http.MethodDelete
		}
	}
	return ""
}
