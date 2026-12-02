package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/vmihailenco/msgpack/v5"

	"github.com/spujadas/departure-board-server-go/board"
	"github.com/spujadas/departure-board-server-go/messages"
)

func newTestServer() *Server {
	b := board.NewBoard(192, 32)
	for _, y := range []int{0, 11, 22} {
		b.Sections = append(b.Sections, board.NewBoardSection(0, y, 192, 10))
	}
	return New(b, nil, 30)
}

func connect(t *testing.T, s *Server) *websocket.Conn {
	t.Helper()
	ts := httptest.NewServer(http.HandlerFunc(s.handleBoard))
	t.Cleanup(ts.Close)
	conn, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(ts.URL, "http"), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	return conn
}

// advance simulates frames, as the animation loop does.
func advance(s *Server, ms int) {
	for ms > 0 {
		delta := min(ms, 33)
		s.mu.Lock()
		s.board.Update(delta)
		s.mu.Unlock()
		ms -= delta
	}
}

func litPixels(s *Server) [][5]int {
	s.mu.Lock()
	defer s.mu.Unlock()
	lit := [][5]int{}
	frame := s.board.Frame()
	for i := 0; i < len(frame); i += 3 {
		if frame[i]|frame[i+1]|frame[i+2] != 0 {
			lit = append(lit, [5]int{i / 3 % 192, i / 3 / 192, int(frame[i]), int(frame[i+1]), int(frame[i+2])})
		}
	}
	return lit
}

func TestProtocol(t *testing.T) {
	data, err := os.ReadFile("../testdata/protocol.json")
	if err != nil {
		t.Fatal(err)
	}
	var vectors struct {
		Cases []struct {
			Name  string
			Steps []struct {
				Send      []byte // base64
				Statuses  [][2]any
				AdvanceMs int `json:"advance_ms"`
				Lit       [][5]int
			}
		}
	}
	if err := json.Unmarshal(data, &vectors); err != nil {
		t.Fatal(err)
	}
	if len(vectors.Cases) == 0 {
		t.Fatal("no cases")
	}

	for _, c := range vectors.Cases {
		t.Run(c.Name, func(t *testing.T) {
			s := newTestServer()
			conn := connect(t, s)
			for i, step := range c.Steps {
				if step.Send == nil {
					advance(s, step.AdvanceMs)
					if lit := litPixels(s); !reflect.DeepEqual(lit, step.Lit) {
						t.Fatalf("step %d: got %v, expected %v", i, lit, step.Lit)
					}
					continue
				}
				if err := conn.WriteMessage(websocket.BinaryMessage, step.Send); err != nil {
					t.Fatal(err)
				}
				_, data, err := conn.ReadMessage()
				if err != nil {
					t.Fatal(err)
				}
				var resp messages.BoardSectionsUpdateResponse
				if err := msgpack.Unmarshal(data, &resp); err != nil {
					t.Fatal(err)
				}
				got, expected := "", ""
				for _, status := range resp.Statuses {
					got += fmt.Sprintf("%d:%s ", status.SectionIndex, status.Status)
				}
				for _, status := range step.Statuses {
					expected += fmt.Sprintf("%v:%v ", status[0], status[1])
				}
				if got != expected {
					t.Fatalf("step %d: got %s, expected %s", i, got, expected)
				}
			}
		})
	}
}

func TestRejectedMessages(t *testing.T) {
	tests := []struct {
		name string
		data []byte
		code int
	}{
		{"not MessagePack", []byte{0xc1}, websocket.CloseInvalidFramePayloadData},
		{"empty", []byte{}, websocket.CloseInvalidFramePayloadData},
		{"wrong type", []byte("\x81\xa8requests\xa1x"), websocket.CloseInvalidFramePayloadData},
		{"too large", make([]byte, MaxMessageSize+1), websocket.CloseMessageTooBig},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			disconnected := make(chan bool, 1)
			s := newTestServer()
			s.OnClientDisconnect = func() { disconnected <- true }
			conn := connect(t, s)
			if err := conn.WriteMessage(websocket.BinaryMessage, tt.data); err != nil {
				t.Fatal(err)
			}
			if _, _, err := conn.ReadMessage(); !websocket.IsCloseError(err, tt.code) {
				t.Fatalf("unexpected error: %v", err)
			}
			<-disconnected
		})
	}
}

// A connection lost without a close may only time out after the client has
// reconnected: its disconnection mustn't reset the board.
func TestStaleDisconnect(t *testing.T) {
	disconnected := make(chan bool, 2)
	s := newTestServer()
	s.OnClientDisconnect = func() { disconnected <- true }
	roundTrip := func(conn *websocket.Conn) {
		data, _ := msgpack.Marshal(&messages.BoardSectionsUpdateRequest{})
		if err := conn.WriteMessage(websocket.BinaryMessage, data); err != nil {
			t.Fatal(err)
		}
		if _, _, err := conn.ReadMessage(); err != nil {
			t.Fatal(err)
		}
	}
	old := connect(t, s)
	roundTrip(old)
	latest := connect(t, s)
	roundTrip(latest)

	old.Close()
	select {
	case <-disconnected:
		t.Fatal("old connection reset the board")
	case <-time.After(200 * time.Millisecond):
	}

	latest.Close()
	select {
	case <-disconnected:
	case <-time.After(2 * time.Second):
		t.Fatal("latest connection didn't reset the board")
	}
}
