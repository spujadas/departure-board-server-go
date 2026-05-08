package board

// Board holds the full display state: a set of independently animated
// sections that are composited together each frame.
type Board struct {
	Width, Height int
	Sections      []*BoardSection

	frame []byte // reused each tick to avoid per-frame allocation
}

func NewBoard(w, h int) *Board {
	return &Board{
		Width:  w,
		Height: h,
		frame:  make([]byte, w*h*3),
	}
}

func (b *Board) Reset() {
	for _, s := range b.Sections {
		s.Reset()
	}
}

// Update advances all section animations by deltaMs milliseconds.
func (b *Board) Update(deltaMs int) {
	for _, s := range b.Sections {
		s.Update(deltaMs)
	}
}

// Frame composites all sections and returns the current display frame.
// The returned slice is owned by the Board and must be consumed before the
// next call to Frame.
func (b *Board) Frame() []byte {
	clear(b.frame)
	for _, s := range b.Sections {
		s.RenderTo(b.frame, b.Width, b.Height)
	}
	return b.frame
}
