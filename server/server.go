package server

import (
	"log"
	"net/http"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"github.com/vmihailenco/msgpack/v5"

	"github.com/spujadas/departure-board-server-go/board"
	"github.com/spujadas/departure-board-server-go/display"
	"github.com/spujadas/departure-board-server-go/messages"
)

// MaxMessageSize is the size in bytes above which a message closes the connection.
const MaxMessageSize = 4 << 20

type Server struct {
	board              *board.Board
	display            display.Display
	fps                int
	upgrader           websocket.Upgrader
	mu                 sync.Mutex
	latestClient       uint64 // id of the latest connection, guarded by mu
	OnClientDisconnect func()
}

func New(b *board.Board, disp display.Display, fps int) *Server {
	return &Server{
		board:   b,
		display: disp,
		fps:     fps,
		upgrader: websocket.Upgrader{
			// browsers always send an Origin header, board clients don't: reject
			// browsers, so that web pages can't write to the board
			CheckOrigin: func(r *http.Request) bool { return r.Header.Get("Origin") == "" },
		},
	}
}

func (s *Server) ListenAndServe(addr string) error {
	go s.animationLoop()

	mux := http.NewServeMux()
	mux.HandleFunc("/board", s.handleBoard)
	mux.HandleFunc("/health", s.handleHealth)

	return http.ListenAndServe(addr, mux)
}

// animationLoop drives the display at the configured frame rate, independent
// of incoming WebSocket messages. Uses a non-drifting ticker so missed frames
// don't accumulate.
func (s *Server) animationLoop() {
	interval := time.Second / time.Duration(s.fps)
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	var last time.Time

	for t := range ticker.C {
		var deltaMs int
		if !last.IsZero() {
			deltaMs = int(t.Sub(last).Milliseconds())
		}
		last = t

		s.mu.Lock()
		s.board.Update(deltaMs)
		frame := s.board.Frame()
		err := s.display.Render(frame, s.board.Width, s.board.Height)
		s.mu.Unlock()

		if err != nil {
			log.Printf("display render error: %v", err)
		}
	}
}

func (s *Server) handleBoard(w http.ResponseWriter, r *http.Request) {
	conn, err := s.upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Printf("websocket upgrade: %v", err)
		return
	}
	defer conn.Close()
	conn.SetReadLimit(MaxMessageSize)
	s.mu.Lock()
	s.latestClient++
	id := s.latestClient
	s.mu.Unlock()
	log.Printf("client connected: %s", r.RemoteAddr)

	for {
		_, data, err := conn.ReadMessage()
		if err != nil {
			if websocket.IsUnexpectedCloseError(err, websocket.CloseGoingAway, websocket.CloseNormalClosure) {
				log.Printf("connection error: %v", err)
			}
			break
		}

		var req messages.BoardSectionsUpdateRequest
		if err := msgpack.Unmarshal(data, &req); err != nil {
			log.Printf("decode error: %v", err)
			// close, as a client waiting for a response would wait forever
			message := websocket.FormatCloseMessage(websocket.CloseInvalidFramePayloadData, "not a valid message")
			conn.WriteControl(websocket.CloseMessage, message, time.Now().Add(time.Second))
			break
		}

		resp := s.applyUpdate(req)

		respData, err := msgpack.Marshal(&resp)
		if err != nil {
			log.Printf("encode error: %v", err)
			continue
		}

		if err := conn.WriteMessage(websocket.BinaryMessage, respData); err != nil {
			log.Printf("write error: %v", err)
			break
		}
	}

	log.Printf("client disconnected: %s", r.RemoteAddr)
	if s.OnClientDisconnect != nil {
		s.mu.Lock()
		// a connection lost without a close (e.g. Wi-Fi drop) may only time out
		// after the client has reconnected: don't wipe the new client's content
		if id == s.latestClient {
			s.OnClientDisconnect()
		}
		s.mu.Unlock()
	}
}

func (s *Server) applyUpdate(req messages.BoardSectionsUpdateRequest) messages.BoardSectionsUpdateResponse {
	s.mu.Lock()
	defer s.mu.Unlock()

	statuses := make([]messages.SectionStatus, 0, len(req.Requests))

	for _, r := range req.Requests {
		idx := r.SectionIndex
		if idx < 0 || idx >= len(s.board.Sections) {
			statuses = append(statuses, messages.SectionStatus{SectionIndex: idx, Status: "noexists"})
			continue
		}
		if err := r.Validate(); err != nil {
			log.Printf("section %d: %v", idx, err)
			statuses = append(statuses, messages.SectionStatus{SectionIndex: idx, Status: "invalid"})
			continue
		}
		s.board.Sections[idx].ApplyUpdate(r)
		statuses = append(statuses, messages.SectionStatus{SectionIndex: idx, Status: "ok"})
	}

	return messages.BoardSectionsUpdateResponse{Statuses: statuses}
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusOK)
}
