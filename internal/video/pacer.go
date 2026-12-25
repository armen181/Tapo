package video

// pacer smooths bursty frame arrival: the feed ticks it at the camera's
// frame rate. When it falls behind it skips ahead to stay live.
type pacer struct{ q []Frame }

const (
	pacerMax  = 4 // more than this queued: we're behind
	pacerKeep = 2 // …then keep only the newest 2
)

// push queues a frame; it never holds more than pacerMax+1 (enough for tick
// to see it is behind), so a stalled ticker can't pile up frames.
func (p *pacer) push(f Frame) {
	p.q = append(p.q, f)
	if len(p.q) > pacerMax+1 {
		p.q = append(p.q[:0], p.q[len(p.q)-pacerMax-1:]...)
	}
}

func (p *pacer) tick() (Frame, bool) {
	if len(p.q) > pacerMax {
		p.q = append(p.q[:0], p.q[len(p.q)-pacerKeep:]...)
	}
	if len(p.q) == 0 {
		return Frame{}, false
	}
	f := p.q[0]
	p.q = append(p.q[:0], p.q[1:]...)
	return f, true
}

func (p *pacer) reset() { p.q = p.q[:0] }
