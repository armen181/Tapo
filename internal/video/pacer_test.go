package video

import "testing"

func fr(id int) Frame { return Frame{FPS: float64(id)} } // FPS doubles as an id here

func TestPacer_FIFO(t *testing.T) {
	var p pacer
	for i := 1; i <= 3; i++ {
		p.push(fr(i))
	}
	for i := 1; i <= 3; i++ {
		f, ok := p.tick()
		if !ok || f.FPS != float64(i) {
			t.Fatalf("tick %d = %v, %v", i, f.FPS, ok)
		}
	}
	if _, ok := p.tick(); ok {
		t.Fatal("tick on an empty pacer returned a frame")
	}
}

func TestPacer_DropsWhenBehind(t *testing.T) {
	var p pacer
	for i := 0; i < 10; i++ {
		p.push(fr(i))
	}
	if f, ok := p.tick(); !ok || f.FPS != 8 {
		t.Fatalf("tick = %v, %v; want frame 8 (only the newest 2 kept)", f.FPS, ok)
	}
	if f, ok := p.tick(); !ok || f.FPS != 9 {
		t.Fatalf("second tick = %v, %v; want frame 9", f.FPS, ok)
	}
}

func TestPacer_Bounded(t *testing.T) {
	var p pacer
	for i := 0; i < 100; i++ {
		p.push(Frame{})
	}
	if n := len(p.q); n > pacerMax+1 { // one more than pacerMax: enough to know it's behind
		t.Fatalf("%d frames queued between ticks, want ≤ %d", n, pacerMax+1)
	}
}
