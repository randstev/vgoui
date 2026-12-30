package platform

// SetInputMethodEnabled turns the input method of macOS on or off (on by
// default) for the windows made after it, see ime_darwin.go; elsewhere it
// does nothing (Windows has it always, Linux as the desktop has it)
func SetInputMethodEnabled(enabled bool) {
	setInputMethodEnabled(enabled)
}
