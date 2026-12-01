package messages

type NoMovement struct {
	XOffsetInit int `msgpack:"x_offset_init"`
	YOffsetInit int `msgpack:"y_offset_init"`
}

type StaticContent struct {
	TotalDuration int `msgpack:"total_duration"`
	XOffsetInit   int `msgpack:"x_offset_init"`
	YOffsetInit   int `msgpack:"y_offset_init"`
}

type ScrollingContent struct {
	StepDuration  int `msgpack:"step_duration"`
	TotalSteps    int `msgpack:"total_steps"`
	DeltaXPerStep int `msgpack:"delta_x_per_step"`
	DeltaYPerStep int `msgpack:"delta_y_per_step"`
	XOffsetInit   int `msgpack:"x_offset_init"`
	YOffsetInit   int `msgpack:"y_offset_init"`
}

type Movement struct {
	NoMovement       *NoMovement       `msgpack:"no_movement"`
	StaticContent    *StaticContent    `msgpack:"static_content"`
	ScrollingContent *ScrollingContent `msgpack:"scrolling_content"`
}

type BoardSectionContent struct {
	Pixels  []byte `msgpack:"pixels"`
	Width   int    `msgpack:"w"`
	Height  int    `msgpack:"h"`
	RepeatX bool   `msgpack:"repeat_x"`
	RepeatY bool   `msgpack:"repeat_y"`
}

type BoardSectionUpdateRequest struct {
	SectionIndex     int                 `msgpack:"section_index"`
	Content          BoardSectionContent `msgpack:"content"`
	Movements        []Movement          `msgpack:"movements"`
	ContinueMovement bool                `msgpack:"continue_movement"`
}

type BoardSectionsUpdateRequest struct {
	Requests []BoardSectionUpdateRequest `msgpack:"requests"`
}

type SectionStatus struct {
	SectionIndex int    `msgpack:"section_index"`
	Status       string `msgpack:"status"` // "ok" | "noexists" | "invalid"
}

type BoardSectionsUpdateResponse struct {
	Statuses []SectionStatus `msgpack:"statuses"`
}
