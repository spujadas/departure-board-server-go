package main

import (
	"flag"
	"fmt"
	"log"
	"net"
	"os"

	"github.com/spujadas/departure-board-server-go/board"
	"github.com/spujadas/departure-board-server-go/display"
	"github.com/spujadas/departure-board-server-go/server"
)

func main() {
	addr := flag.String("addr", ":50051", "listen address")
	boardW := flag.Int("width", 192, "board width in pixels")
	boardH := flag.Int("height", 32, "board height in pixels")
	fps := flag.Int("fps", 30, "animation frames per second")
	displayType := flag.String("display", "virtual", "display backend: virtual | led")
	flag.Parse()

	if v := os.Getenv("DEPARTURE_BOARD_ADDR"); v != "" {
		*addr = v
	}

	b := newBoard(*boardW, *boardH)

	disp, err := newDisplay(*displayType, *boardW, *boardH)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	defer disp.Close()

	b.Reset()
	setDefaultContent(b, *addr)

	s := server.New(b, disp, *fps)
	s.OnClientDisconnect = func() { setDefaultContent(b, *addr) }
	log.Printf("departure board server listening on %s (%dx%d @ %d fps, display=%s)",
		*addr, *boardW, *boardH, *fps, *displayType)
	log.Fatal(s.ListenAndServe(*addr))
}

// newBoard creates the standard 3-row board layout (192×32, rows at y=0/11/22).
// Extend this if you need different layouts or runtime configuration.
func newBoard(w, h int) *board.Board {
	b := board.NewBoard(w, h)
	rowH := 10
	gaps := []int{0, 11, 22}
	b.Sections = make([]*board.BoardSection, len(gaps))
	for i, y := range gaps {
		b.Sections[i] = board.NewBoardSection(0, y, w, rowH)
	}
	return b
}

// setDefaultContent renders the IP address and port onto the board sections.
// Called at startup and whenever a client disconnects.
func setDefaultContent(b *board.Board, addr string) {
	if len(b.Sections) == 0 {
		return
	}
	_, port, err := net.SplitHostPort(addr)
	if err != nil || port == "" {
		port = "50051"
	}
	ip := localIP()

	// amber palette: dim for the label, bright for the connection details
	texts := []struct{ text string; r, g, b byte }{
		{"DEPARTURE BOARD", 160, 80, 0},
		{"IP " + ip, 255, 140, 0},
		{"PORT " + port, 255, 140, 0},
	}
	for i, t := range texts {
		if i >= len(b.Sections) {
			break
		}
		s := b.Sections[i]
		s.SetContent(board.RenderText(t.text, s.OutputW, s.OutputH, t.r, t.g, t.b))
		s.ResetMovement()
	}
}

func localIP() string {
	ifaces, err := net.Interfaces()
	if err != nil {
		return "?.?.?.?"
	}
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, _ := iface.Addrs()
		for _, addr := range addrs {
			var ip net.IP
			switch v := addr.(type) {
			case *net.IPNet:
				ip = v.IP
			case *net.IPAddr:
				ip = v.IP
			}
			if ip4 := ip.To4(); ip4 != nil {
				return ip4.String()
			}
		}
	}
	return "?.?.?.?"
}

func newDisplay(kind string, w, h int) (display.Display, error) {
	switch kind {
	case "virtual":
		return display.NewVirtual(w, h), nil
	case "led":
		return display.NewLEDDisplay(w, h)
	default:
		return nil, fmt.Errorf("unknown display type %q (choices: virtual, led)", kind)
	}
}
