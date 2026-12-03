package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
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

func TestLocalMCPHandlerLimitsRequestBody(t *testing.T) {
	handler := localMCPHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, err := io.ReadAll(r.Body)
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			w.WriteHeader(http.StatusRequestEntityTooLarge)
			return
		}
		if err != nil {
			t.Errorf("read body: %v", err)
		}
	}), 4546)
	for _, tc := range []struct {
		size int
		want int
	}{{1 << 20, http.StatusOK}, {(1 << 20) + 1, http.StatusRequestEntityTooLarge}} {
		r := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:4546/mcp", strings.NewReader(strings.Repeat("x", tc.size)))
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != tc.want {
			t.Errorf("body size %d: got %d, want %d", tc.size, w.Code, tc.want)
		}
	}
}

func TestServeMCPHTTPWaitsForActiveRequests(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	listener.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	started, release, returned := make(chan struct{}), make(chan struct{}), make(chan error, 1)
	defer close(release)
	go func() {
		returned <- serveMCPHTTP(ctx, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			close(started)
			<-release
			w.WriteHeader(http.StatusNoContent)
		}), port)
	}()
	requestDone := make(chan error, 1)
	go func() {
		url := "http://" + net.JoinHostPort("127.0.0.1", fmt.Sprint(port)) + "/mcp"
		for i := 0; i < 100; i++ {
			resp, err := http.Get(url)
			if err == nil {
				resp.Body.Close()
				requestDone <- nil
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
		requestDone <- errors.New("server did not start")
	}()
	select {
	case <-started:
	case err := <-requestDone:
		t.Fatalf("request did not start: %v", err)
	case <-time.After(3 * time.Second):
		t.Fatal("request did not start")
	}
	cancel()
	select {
	case err := <-returned:
		t.Fatalf("server returned while request was active: %v", err)
	case <-time.After(150 * time.Millisecond):
	}
	// Let the in-flight handler finish before waiting for shutdown.
	release <- struct{}{}
	select {
	case err := <-returned:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("server did not finish shutdown")
	}
	if err := <-requestDone; err != nil {
		t.Fatal(err)
	}
}
