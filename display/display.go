package display

// Display renders a flat RGB frame buffer (width*height*3 bytes, row-major).
type Display interface {
	Render(frame []byte, width, height int) error
	Close() error
}
