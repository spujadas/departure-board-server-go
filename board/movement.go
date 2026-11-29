package board

import "github.com/spujadas/departure-board-server-go/messages"

// Movement is implemented by all movement types. The offsets it exposes
// are relative to the top-left corner of the board section.
type Movement interface {
	Reset()
	ResetAt(x, y int) // carries the offset from the previous cycle segment
	Update(deltaMs int) bool
	XOffset() int
	YOffset() int
	SetOffset(x, y int)
	IsDone() bool
	ExtraTime() int // ms of time past the end, used when cycling segments
}

// --- noMovement ---

type noMovement struct {
	xInit, yInit int
	x, y         int
}

func (m *noMovement) Reset()               { m.x, m.y = m.xInit, m.yInit }
func (m *noMovement) ResetAt(x, y int)     { m.xInit, m.yInit = x, y; m.Reset() }
func (m *noMovement) Update(int) bool      { return false }
func (m *noMovement) XOffset() int         { return m.x }
func (m *noMovement) YOffset() int         { return m.y }
func (m *noMovement) SetOffset(x, y int)   { m.x, m.y = x, y }
func (m *noMovement) IsDone() bool         { return false }
func (m *noMovement) ExtraTime() int       { return 0 }

// --- staticContent ---

type staticContent struct {
	totalDuration int
	xInit, yInit  int
	x, y          int
	elapsed       int
	done          bool
	extra         int
}

func (m *staticContent) Reset() {
	m.x, m.y = m.xInit, m.yInit
	m.elapsed, m.extra = 0, 0
	m.done = false
}

func (m *staticContent) ResetAt(x, y int) { m.xInit, m.yInit = x, y; m.Reset() }

func (m *staticContent) Update(deltaMs int) bool {
	if m.totalDuration == 0 {
		return false
	}
	m.elapsed += deltaMs
	if m.elapsed >= m.totalDuration {
		m.extra = m.elapsed - m.totalDuration
		m.elapsed = m.totalDuration
		m.done = true
	}
	return false
}

func (m *staticContent) XOffset() int       { return m.x }
func (m *staticContent) YOffset() int       { return m.y }
func (m *staticContent) SetOffset(x, y int) { m.x, m.y = x, y }
func (m *staticContent) IsDone() bool       { return m.done }
func (m *staticContent) ExtraTime() int     { return m.extra }

// --- scrollingContent ---

type scrollingContent struct {
	stepDuration  int
	totalSteps    int
	deltaX, deltaY int
	xInit, yInit  int
	x, y          int
	elapsed       int
	currentStep   int
	done          bool
	extra         int
	totalDuration int // totalSteps * stepDuration; 0 means scroll forever
}

func (m *scrollingContent) Reset() {
	// first scroll happens at t==0, matching the Python behaviour
	m.x = m.xInit + m.deltaX
	m.y = m.yInit + m.deltaY
	m.elapsed = 0
	m.currentStep = 0
	m.done = false
	m.extra = 0
}

func (m *scrollingContent) ResetAt(x, y int) { m.xInit, m.yInit = x, y; m.Reset() }

func (m *scrollingContent) Update(deltaMs int) bool {
	newElapsed := m.elapsed + deltaMs

	if m.totalDuration == 0 {
		// perpetual scroll: advance steps then reset clock to avoid overflow
		newStep := newElapsed / m.stepDuration
		delta := newStep - m.currentStep
		m.x += delta * m.deltaX
		m.y += delta * m.deltaY
		m.currentStep = 0
		m.elapsed = newElapsed % m.stepDuration
		return delta > 0
	}

	if newElapsed >= m.totalDuration {
		m.done = true
		delta := (m.totalSteps - 1) - m.currentStep
		m.x += delta * m.deltaX
		m.y += delta * m.deltaY
		m.currentStep = m.totalSteps - 1
		m.extra = newElapsed - m.totalDuration
		m.elapsed = m.totalDuration
		return delta > 0
	}

	newStep := newElapsed / m.stepDuration
	delta := newStep - m.currentStep
	m.x += delta * m.deltaX
	m.y += delta * m.deltaY
	m.currentStep = newStep
	m.elapsed = newElapsed
	return delta > 0
}

func (m *scrollingContent) XOffset() int       { return m.x }
func (m *scrollingContent) YOffset() int       { return m.y }
func (m *scrollingContent) SetOffset(x, y int) { m.x, m.y = x, y }
func (m *scrollingContent) IsDone() bool       { return m.done }
func (m *scrollingContent) ExtraTime() int     { return m.extra }

// --- movementCycle ---

type movementCycle struct {
	segments []Movement
	cur      int
	x, y     int
}

func (m *movementCycle) Reset() {
	m.cur = 0
	m.segments[0].Reset()
	m.x = m.segments[0].XOffset()
	m.y = m.segments[0].YOffset()
}

func (m *movementCycle) ResetAt(x, y int) {
	m.segments[0].ResetAt(x, y)
	m.cur = 0
	m.x = m.segments[0].XOffset()
	m.y = m.segments[0].YOffset()
}

func (m *movementCycle) Update(deltaMs int) bool {
	oldX, oldY := m.x, m.y

	for {
		m.segments[m.cur].Update(deltaMs)
		if !m.segments[m.cur].IsDone() {
			break
		}
		deltaMs = m.segments[m.cur].ExtraTime()
		nx := m.segments[m.cur].XOffset()
		ny := m.segments[m.cur].YOffset()
		m.cur = (m.cur + 1) % len(m.segments)
		m.segments[m.cur].ResetAt(nx, ny)
	}

	m.x = m.segments[m.cur].XOffset()
	m.y = m.segments[m.cur].YOffset()
	return m.x != oldX || m.y != oldY
}

func (m *movementCycle) XOffset() int       { return m.x }
func (m *movementCycle) YOffset() int       { return m.y }
func (m *movementCycle) SetOffset(x, y int) { m.x, m.y = x, y; m.segments[m.cur].SetOffset(x, y) }
func (m *movementCycle) IsDone() bool       { return false }
func (m *movementCycle) ExtraTime() int     { return 0 }

// BuildMovement constructs a Movement from the incoming message definitions.
func BuildMovement(movs []messages.Movement) Movement {
	if len(movs) == 0 {
		return &noMovement{}
	}
	if len(movs) == 1 {
		m := buildOne(movs[0])
		m.Reset()
		return m
	}
	segs := make([]Movement, len(movs))
	for i, mov := range movs {
		segs[i] = buildOne(mov)
	}
	mc := &movementCycle{segments: segs}
	mc.Reset()
	return mc
}

func buildOne(mov messages.Movement) Movement {
	if mov.NoMovement != nil {
		return &noMovement{xInit: mov.NoMovement.XOffsetInit, yInit: mov.NoMovement.YOffsetInit}
	}
	if mov.StaticContent != nil {
		sc := mov.StaticContent
		return &staticContent{totalDuration: sc.TotalDuration, xInit: sc.XOffsetInit, yInit: sc.YOffsetInit}
	}
	if mov.ScrollingContent != nil {
		sc := mov.ScrollingContent
		return &scrollingContent{
			stepDuration:  sc.StepDuration,
			totalSteps:    sc.TotalSteps,
			deltaX:        sc.DeltaXPerStep,
			deltaY:        sc.DeltaYPerStep,
			xInit:         sc.XOffsetInit,
			yInit:         sc.YOffsetInit,
			totalDuration: sc.TotalSteps * sc.StepDuration,
		}
	}
	return &noMovement{}
}
