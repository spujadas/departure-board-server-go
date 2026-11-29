package board

import "github.com/spujadas/departure-board-server-go/messages"

// SectionContent holds the raw pixel buffer for one board section.
// Pixels are flat RGB bytes: pixel at (x,y) starts at (y*Width+x)*3.
type SectionContent struct {
	Pixels  []byte
	Width   int
	Height  int
	RepeatX bool
	RepeatY bool
}

// BoardSection is a rectangular region of the display with its own content
// and independent animation movement.
type BoardSection struct {
	OutputX, OutputY int // top-left corner on the full display
	OutputW, OutputH int // clipping box for this section

	content  SectionContent
	movement Movement
}

func NewBoardSection(x, y, w, h int) *BoardSection {
	return &BoardSection{
		OutputX: x, OutputY: y, OutputW: w, OutputH: h,
		movement: &noMovement{},
	}
}

func (s *BoardSection) SetContent(c SectionContent) {
	s.content = c
}

func (s *BoardSection) SetMovement(m Movement) {
	s.movement = m
}

func (s *BoardSection) Reset() {
	s.movement.Reset()
}

func (s *BoardSection) ResetMovement() {
	s.movement = &noMovement{}
}

// Update advances the animation by deltaMs milliseconds.
func (s *BoardSection) Update(deltaMs int) {
	s.movement.Update(deltaMs)
	s.wrapOffset()
}

// wrapOffset keeps the scroll offset within one content-width of the origin
// so that repeat-based tiling is always in view. Mirrors Python's _wrap_offset.
func (s *BoardSection) wrapOffset() {
	xOff := s.movement.XOffset()
	yOff := s.movement.YOffset()
	cW := s.content.Width
	cH := s.content.Height
	changed := false

	if cW > 0 && xOff <= -cW {
		xOff = pyMod(xOff-1, cW) - cW + 1
		changed = true
	}
	if cH > 0 && yOff <= -cH {
		yOff = pyMod(yOff-1, cH) - cH + 1
		changed = true
	}

	if changed {
		s.movement.SetOffset(xOff, yOff)
	}
}

// pyMod returns the Python-compatible modulo result, which is always
// non-negative when b > 0. Go's % can return negative values for negative a.
func pyMod(a, b int) int {
	return ((a % b) + b) % b
}

// ApplyUpdate applies an incoming section update, respecting continue_movement.
func (s *BoardSection) ApplyUpdate(req messages.BoardSectionUpdateRequest) {
	prevW := s.content.Width
	prevH := s.content.Height

	s.content = SectionContent{
		Pixels:  req.Content.Pixels,
		Width:   req.Content.Width,
		Height:  req.Content.Height,
		RepeatX: req.Content.RepeatX,
		RepeatY: req.Content.RepeatY,
	}

	// If ContinueMovement is set and the content dimensions are unchanged,
	// keep the current movement running (e.g. scrolling text that updates
	// mid-scroll without jumping back to the start).
	dimensionsChanged := s.content.Width != prevW || s.content.Height != prevH
	if !req.ContinueMovement || dimensionsChanged {
		if len(req.Movements) > 0 {
			s.movement = BuildMovement(req.Movements)
		}
	}
}

// RenderTo composites this section's current frame onto the full display
// buffer. frame is width*height*3 bytes, row-major RGB.
func (s *BoardSection) RenderTo(frame []byte, frameW, frameH int) {
	if len(s.content.Pixels) == 0 || s.content.Width == 0 || s.content.Height == 0 {
		return
	}

	xOff := s.movement.XOffset()
	yOff := s.movement.YOffset()
	cW := s.content.Width
	cH := s.content.Height

	xOffsets := repeatOffsets(xOff, cW, s.OutputW, s.content.RepeatX)
	yOffsets := repeatOffsets(yOff, cH, s.OutputH, s.content.RepeatY)

	for _, ox := range xOffsets {
		for _, oy := range yOffsets {
			if ox >= s.OutputW || ox+cW <= 0 || oy >= s.OutputH || oy+cH <= 0 {
				continue
			}
			s.blit(frame, frameW, frameH, ox, oy)
		}
	}
}

// repeatOffsets mirrors Python's repeated_offsets: if the content doesn't
// fill the section and repeat is on, add a second origin one content-size away.
func repeatOffsets(offset, contentSize, displaySize int, repeat bool) []int {
	offs := []int{offset}
	if repeat && offset+contentSize > 0 && offset+contentSize < displaySize {
		offs = append(offs, offset+contentSize)
	}
	return offs
}

func (s *BoardSection) blit(frame []byte, frameW, frameH, xOff, yOff int) {
	cW := s.content.Width
	cH := s.content.Height

	for cy := 0; cy < cH; cy++ {
		fy := s.OutputY + yOff + cy
		if fy < s.OutputY || fy >= s.OutputY+s.OutputH || fy < 0 || fy >= frameH {
			continue
		}
		rowSrc := cy * cW * 3
		rowDst := fy * frameW * 3
		for cx := 0; cx < cW; cx++ {
			fx := s.OutputX + xOff + cx
			if fx < s.OutputX || fx >= s.OutputX+s.OutputW || fx < 0 || fx >= frameW {
				continue
			}
			src := rowSrc + cx*3
			dst := rowDst + fx*3
			frame[dst] = s.content.Pixels[src]
			frame[dst+1] = s.content.Pixels[src+1]
			frame[dst+2] = s.content.Pixels[src+2]
		}
	}
}
