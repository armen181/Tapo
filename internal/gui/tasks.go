package gui

// run executes work off the UI goroutine. work returns a function that is
// applied on the UI goroutine at the next frame (or by Drain in tests), so
// the window never waits on the network, the keychain or FFmpeg.
func (u *UI) run(work func() func()) {
	u.pending.Add(1)
	go func() {
		defer u.pending.Done()
		apply := work()
		u.mu.Lock()
		u.results = append(u.results, apply)
		u.mu.Unlock()
		u.redraw()
	}()
}

// applyPending applies finished background results (UI goroutine only).
func (u *UI) applyPending() {
	u.mu.Lock()
	rs := u.results
	u.results = nil
	u.mu.Unlock()
	for _, apply := range rs {
		if apply != nil {
			apply()
		}
	}
}

// Drain waits for every background task (including ones started by
// results) and applies the results. For tests.
func (u *UI) Drain() {
	for {
		u.pending.Wait()
		u.mu.Lock()
		n := len(u.results)
		u.mu.Unlock()
		if n == 0 {
			return
		}
		u.applyPending()
	}
}

func (u *UI) redraw() {
	if u.invalidate != nil {
		u.invalidate()
	}
}

// post applies f on the UI goroutine at the next frame (from any goroutine).
func (u *UI) post(f func()) {
	u.mu.Lock()
	u.results = append(u.results, f)
	u.mu.Unlock()
	u.redraw()
}
