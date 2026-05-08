package server

import (
	"log"
	"net/http"
	"os"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"github.com/vmihailenco/msgpack/v5"

	"github.com/spujadas/departure-board-server/board"
	"github.com/spujadas/departure-board-server/display"
	"github.com/spujadas/departure-board-server/messages"
)

type Server struct {
	board    *board.Board
	display  display.Display
	fps      int
	upgrader websocket.Upgrader
	mu       sync.Mutex
}

func New(b *board.Board, disp display.Display, fps int) *Server {
	return &Server{
		board:   b,
		display: disp,
		fps:     fps,
		upgrader: websocket.Upgrader{
			CheckOrigin: func(r *http.Request) bool { return true },
		},
	}
}

func (s *Server) ListenAndServe(addr string) error {
	go s.animationLoop()

	mux := http.NewServeMux()
	mux.HandleFunc("/board", s.handleBoard)
	mux.HandleFunc("/health", s.handleHealth)
	mux.HandleFunc("/shutdown", s.handleShutdown)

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
			continue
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
		s.board.Sections[idx].ApplyUpdate(r)
		statuses = append(statuses, messages.SectionStatus{SectionIndex: idx, Status: "ok"})
	}

	return messages.BoardSectionsUpdateResponse{Statuses: statuses}
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusOK)
}

func (s *Server) handleShutdown(w http.ResponseWriter, r *http.Request) {
	token := os.Getenv("RSHUTDOWN_TOKEN")
	if token != "" && r.Header.Get("X-Shutdown-Token") != token {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	w.WriteHeader(http.StatusOK)
	go func() {
		time.Sleep(100 * time.Millisecond)
		log.Println("shutting down")
		os.Exit(0)
	}()
}
