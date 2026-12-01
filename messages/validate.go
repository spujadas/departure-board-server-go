package messages

import (
	"errors"
	"fmt"
)

// Limits, documented in PROTOCOL.md. They also keep calculations within 32
// bits, which is the size of an int on a Raspberry Pi Zero.
const (
	MaxSize     = 4096                // content width and height, in pixels
	MaxOffset   = 1 << 16             // offsets and steps, in pixels
	MaxDuration = 24 * 60 * 60 * 1000 // in ms
)

// Validate returns an error if r can't be displayed. Displaying it regardless
// could stop or freeze the animation loop.
func (r *BoardSectionUpdateRequest) Validate() error {
	if err := r.Content.validate(); err != nil {
		return err
	}
	for i := range r.Movements {
		if err := r.Movements[i].validate(); err != nil {
			return fmt.Errorf("movement %d: %w", i, err)
		}
	}
	return nil
}

func (c *BoardSectionContent) validate() error {
	if c.Width < 0 || c.Width > MaxSize || c.Height < 0 || c.Height > MaxSize {
		return fmt.Errorf("invalid size: %d x %d", c.Width, c.Height)
	}
	if expected := c.Width * c.Height * 3; len(c.Pixels) != expected {
		return fmt.Errorf("invalid size of pixels: %d bytes instead of %d", len(c.Pixels), expected)
	}
	return nil
}

func (m *Movement) validate() error {
	kinds := 0
	var offsets []int

	if nm := m.NoMovement; nm != nil {
		kinds++
		offsets = append(offsets, nm.XOffsetInit, nm.YOffsetInit)
	}
	if sc := m.StaticContent; sc != nil {
		kinds++
		offsets = append(offsets, sc.XOffsetInit, sc.YOffsetInit)
		if sc.TotalDuration < 0 || sc.TotalDuration > MaxDuration {
			return errors.New("invalid total_duration")
		}
	}
	if sc := m.ScrollingContent; sc != nil {
		kinds++
		offsets = append(offsets, sc.XOffsetInit, sc.YOffsetInit, sc.DeltaXPerStep, sc.DeltaYPerStep)
		if sc.StepDuration < 1 || sc.StepDuration > MaxDuration {
			return errors.New("invalid step_duration")
		}
		// division rather than multiplication, which could overflow
		if sc.TotalSteps < 0 || sc.TotalSteps > MaxDuration/sc.StepDuration {
			return errors.New("invalid total_steps")
		}
	}

	if kinds != 1 {
		return fmt.Errorf("%d kinds of movement instead of 1", kinds)
	}
	for _, offset := range offsets {
		if offset < -MaxOffset || offset > MaxOffset {
			return errors.New("invalid offset or step")
		}
	}
	return nil
}
