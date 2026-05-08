package main

import (
	"flag"
	"fmt"
	"log"
	"os"

	"github.com/spujadas/departure-board-server/board"
	"github.com/spujadas/departure-board-server/display"
	"github.com/spujadas/departure-board-server/server"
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

	s := server.New(b, disp, *fps)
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
