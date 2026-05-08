package display

import (
	"bytes"
	"fmt"
	"os"
)

// Virtual renders frames to the terminal using ANSI 24-bit colour and the ▄
// half-block character (background = top pixel, foreground = bottom pixel),
// halving the vertical character count.
type Virtual struct {
	width, height int
	linesWritten  int
}

func NewVirtual(width, height int) *Virtual {
	enableANSI()
	return &Virtual{width: width, height: height}
}

func (v *Virtual) Render(frame []byte, width, height int) error {
	var buf bytes.Buffer

	if v.linesWritten > 0 {
		fmt.Fprintf(&buf, "\x1b[%dA", v.linesWritten)
	}

	lines := 0
	for y := 0; y < height; y += 2 {
		for x := 0; x < width; x++ {
			ti := (y*width + x) * 3
			tr, tg, tb := frame[ti], frame[ti+1], frame[ti+2]

			var br, bg, bb byte
			if y+1 < height {
				bi := ((y+1)*width + x) * 3
				br, bg, bb = frame[bi], frame[bi+1], frame[bi+2]
			}

			fmt.Fprintf(&buf, "\x1b[48;2;%d;%d;%dm\x1b[38;2;%d;%d;%dm▄",
				tr, tg, tb, br, bg, bb)
		}
		buf.WriteString("\x1b[0m\n")
		lines++
	}

	v.linesWritten = lines
	_, err := os.Stdout.Write(buf.Bytes())
	return err
}

func (v *Virtual) Close() error {
	fmt.Print("\x1b[0m")
	return nil
}
