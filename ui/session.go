package ui

// SessionEnding is true in the pass of the user's logging off or shutting
// the computer down: view saves what must not be lost, at once. (On
// Windows and macOS; the close button is not pressed then: CloseRequested
// does not tell of it.)
func (c *Ctx) SessionEnding() bool { return c.ending }

// HoldShutdown keeps the computer from shutting down while view calls it,
// with the reason: Windows shows it to the user ("The text is not saved"),
// who decides. On macOS the window comes to the front and the logging out
// stops.
func (c *Ctx) HoldShutdown(reason string) { c.hold = reason }

func (c *Ctx) sessionEnd(final bool) {
	if c.closed {
		return
	}
	if final {
		c.savePlace()
		return
	}
	if c.inPass { // a dialog of the system is open: there is no way into view
		return
	}
	c.ending = true
	c.ev = event{}
	c.pass()
}

func (c *Ctx) setHold() {
	if c.hold != c.held {
		c.held = c.hold
		c.win.SetShutdownReason(c.hold)
	}
}
