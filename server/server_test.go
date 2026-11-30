package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gorilla/websocket"

	"github.com/spujadas/departure-board-server-go/board"
)

func TestBoardOrigin(t *testing.T) {
	s := New(board.NewBoard(192, 32), nil, 30)
	ts := httptest.NewServer(http.HandlerFunc(s.handleBoard))
	defer ts.Close()
	url := "ws" + strings.TrimPrefix(ts.URL, "http")

	tests := []struct {
		name, origin string
		accepted     bool
	}{
		{"board client", "", true},
		{"web page", "http://example.com", false},
		{"web page with same host", ts.URL, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			header := http.Header{}
			if tt.origin != "" {
				header.Set("Origin", tt.origin)
			}
			conn, resp, err := websocket.DefaultDialer.Dial(url, header)
			if conn != nil {
				defer conn.Close()
			}
			if tt.accepted {
				if err != nil {
					t.Fatalf("connection rejected: %v", err)
				}
				return
			}
			if err == nil {
				t.Fatal("connection accepted")
			}
			if resp == nil || resp.StatusCode != http.StatusForbidden {
				t.Fatalf("unexpected response: %v (%v)", resp, err)
			}
		})
	}
}
