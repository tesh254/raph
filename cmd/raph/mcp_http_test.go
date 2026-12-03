package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestLocalMCPHandler(t *testing.T) {
	handler := localMCPHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}), 4546)
	for _, tt := range []struct {
		host, origin, path string
		want               int
	}{
		{"127.0.0.1:4546", "", "/mcp", http.StatusNoContent},
		{"localhost:4546", "", "/mcp", http.StatusNoContent},
		{"attacker.example:4546", "", "/mcp", http.StatusForbidden},
		{"127.0.0.1:1234", "", "/mcp", http.StatusForbidden},
		{"127.0.0.1:4546", "https://attacker.example", "/mcp", http.StatusForbidden},
		{"127.0.0.1:4546", "", "/", http.StatusNotFound},
	} {
		r := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:4546"+tt.path, nil)
		r.Host = tt.host
		if tt.origin != "" {
			r.Header.Set("Origin", tt.origin)
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != tt.want {
			t.Errorf("host=%q origin=%q path=%q: got %d, want %d", tt.host, tt.origin, tt.path, w.Code, tt.want)
		}
	}
}
