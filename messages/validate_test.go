package messages

import "testing"

func TestValidate(t *testing.T) {
	content := func(size, w, h int) BoardSectionContent {
		return BoardSectionContent{Pixels: make([]byte, size), Width: w, Height: h}
	}
	static := func(duration int) Movement {
		return Movement{StaticContent: &StaticContent{TotalDuration: duration}}
	}
	scroll := func(step, total int) Movement {
		return Movement{ScrollingContent: &ScrollingContent{StepDuration: step, TotalSteps: total, DeltaXPerStep: -1}}
	}
	offset := func(x int) Movement {
		return Movement{NoMovement: &NoMovement{XOffsetInit: x}}
	}
	both := static(1)
	both.NoMovement = &NoMovement{}
	empty := content(0, 0, 0)
	const huge = 1<<31 - 1

	tests := []struct {
		name      string
		content   BoardSectionContent
		movements []Movement
		valid     bool
	}{
		{"content", content(60, 10, 2), nil, true},
		{"no content", empty, nil, true},
		{"no height", content(0, 10, 0), nil, true},
		{"pixels too short", content(59, 10, 2), nil, false},
		{"pixels too long", content(61, 10, 2), nil, false},
		{"no pixels", content(0, 10, 2), nil, false},
		{"negative width", content(0, -1, 2), nil, false},
		{"negative sizes", content(6, -1, -2), nil, false},
		{"size that overflows", content(0, 1<<16, 1<<16), nil, false},
		{"movements", empty, []Movement{static(2000), scroll(100, 10)}, true},
		{"forever", empty, []Movement{static(0)}, true},
		{"perpetual scroll", empty, []Movement{scroll(50, 0)}, true},
		{"negative duration", empty, []Movement{static(1), static(-1)}, false},
		{"long duration", empty, []Movement{static(MaxDuration + 1)}, false},
		{"no step duration", empty, []Movement{scroll(0, 0)}, false},
		{"negative step duration", empty, []Movement{scroll(-1, -1)}, false},
		{"negative steps", empty, []Movement{scroll(1, -1)}, false},
		{"longest scroll", empty, []Movement{scroll(1, MaxDuration)}, true},
		{"steps that overflow", empty, []Movement{scroll(1<<16, 1<<16)}, false},
		{"huge steps", empty, []Movement{scroll(huge, huge)}, false},
		{"no kind of movement", empty, []Movement{{}}, false},
		{"two kinds of movement", empty, []Movement{both}, false},
		{"offset", empty, []Movement{offset(-MaxOffset)}, true},
		{"huge offset", empty, []Movement{offset(huge)}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := BoardSectionUpdateRequest{Content: tt.content, Movements: tt.movements}
			if err := r.Validate(); (err == nil) != tt.valid {
				t.Fatalf("valid: %v expected, got error: %v", tt.valid, err)
			}
		})
	}
}
