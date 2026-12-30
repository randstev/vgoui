//go:build darwin

package platform

import (
	"runtime"
	"sync"
	"unicode/utf16"

	"github.com/ebitengine/purego/objc"
)

// The input method of macOS (Chinese, Japanese, Korean; also the accents
// held on a key), on unless SetInputMethodEnabled(false): each window gets a
// hidden NSTextView, which implements NSTextInputClient itself (its methods
// return NSRange and NSRect structs, which callbacks of purego can't).
// While the focus is in a text box (SetTextInputActive) the text view is
// the first responder, at the caret (SetTextInputRect); elsewhere the view
// of the window is, and the keys come to the library as without the input method:
//
//   - a key goes to the library first, as without the input method (shortcuts, the
//     arrows, Backspace); the keys the library leaves, and all the keys while a
//     composition goes on, go to the text view and so to the input method;
//   - the text committed lands in the text view: textDidChange: hands it
//     to the library as characters. So does the text being composed, marked
//     in the text view: the library shows it in its text box.
//   - the last character stays in the text view: a key held shows the
//     accents of the character before the caret (e -> é è ê), and the one
//     picked replaces it there. A replacement goes to the library as Backspace and
//     the new character. The view is emptied when the library's caret may have
//     moved: a key the library took, a click.

var (
	selInputContext           = objc.RegisterName("inputContext")
	selDiscardMarkedText      = objc.RegisterName("discardMarkedText")
	selSetTextColor           = objc.RegisterName("setTextColor:")
	selSetInsertionPointColor = objc.RegisterName("setInsertionPointColor:")
	selClearColor             = objc.RegisterName("clearColor")
	selOrderFrontCharPalette  = objc.RegisterName("orderFrontCharacterPalette:")
	selSetFrame               = objc.RegisterName("setFrame:")
	selAddSubview             = objc.RegisterName("addSubview:")
	selMakeFirstResponder     = objc.RegisterName("makeFirstResponder:")
	selHasMarkedText          = objc.RegisterName("hasMarkedText")
	selString                 = objc.RegisterName("string")
	selSetString              = objc.RegisterName("setString:")
	selSetRichText            = objc.RegisterName("setRichText:")
	selSetDrawsBackground     = objc.RegisterName("setDrawsBackground:")
	selTextDidChange          = objc.RegisterName("textDidChange:")
	selMarkedRange            = objc.RegisterName("markedRange")
	selSetMarkedText          = objc.RegisterName("setMarkedText:selectedRange:replacementRange:")
	selSelectedRange          = objc.RegisterName("selectedRange")
	selUnmarkText             = objc.RegisterName("unmarkText")
	selSuperview              = objc.RegisterName("superview")
)

var (
	inputMethodEnabled = true

	textInputClassOnce sync.Once
	textInputClass     objc.Class
	textInputDelegate  objc.ID
	// textInputViews are the hidden text views by window
	textInputViews = map[int]objc.ID{}
	// textInputKept is the text left in each text view (see above)
	textInputKept = map[objc.ID][]rune{}
	// textInputActive are the windows whose text view takes the keys now
	textInputActive = map[int]bool{}
)

func setInputMethodEnabled(enabled bool) {
	inputMethodEnabled = enabled
}

func registerTextInputClass() {
	var err error
	textInputClass, err = objc.RegisterClass(
		"XGTextInputView",
		objc.GetClass("NSTextView"),
		nil, nil,
		[]objc.MethodDef{
			{Cmd: selKeyDown, Fn: xgTextInputKeyDown},
			{Cmd: selKeyUp, Fn: xgViewKeyUp},
			{Cmd: selFlagsChanged, Fn: xgViewFlagsChanged},
			{Cmd: selSetMarkedText, Fn: xgTextInputSetMarked},
			// the readers are told of the text box, not of this
			{Cmd: selAccIsElement, Fn: func(objc.ID, objc.SEL) bool { return false }},
			{Cmd: selAccFocused, Fn: xgAccFocused},
		},
	)
	if err != nil {
		panic(err)
	}
	delegateClass, err := objc.RegisterClass(
		"XGTextInputDelegate",
		objc.GetClass("NSObject"),
		nil, nil,
		[]objc.MethodDef{{Cmd: selTextDidChange, Fn: xgTextInputDidChange}},
	)
	if err != nil {
		panic(err)
	}
	textInputDelegate = objc.ID(delegateClass).Send(selAlloc).Send(selInit)
}

// installTextInput gives the window its hidden text view, the first
// responder; called when the window is made, if the input method is on
func installTextInput(win, view objc.ID) {
	if !inputMethodEnabled {
		return
	}
	textInputClassOnce.Do(registerTextInputClass)
	tv := objc.ID(textInputClass).Send(selAlloc).Send(selInitWithFrame, nsRect{Size: nsSize{1, 20}})
	tv.Send(selSetRichText, false)
	// Seen but drawn in no color: a transparent view (alpha 0) counts as
	// hidden, and the input method shows no accents of a held key for it
	clear := objc.ID(objc.GetClass("NSColor")).Send(selClearColor)
	tv.Send(selSetDrawsBackground, false)
	tv.Send(selSetTextColor, clear)
	tv.Send(selSetInsertionPointColor, clear)
	tv.Send(selSetDelegate, textInputDelegate)
	// a line of it goes on beyond the view, which is narrow not to be in the
	// way of the pointer: the window of the input method is by its end
	container := objc.Send[objc.ID](tv, objc.RegisterName("textContainer"))
	container.Send(objc.RegisterName("setWidthTracksTextView:"), false)
	container.Send(objc.RegisterName("setContainerSize:"), nsSize{1e5, 1e5})
	view.Send(selAddSubview, tv)
	tv.Send(selRelease) // the view keeps it
	textInputViews[int(objc.Send[int](win, selWindowNumber))] = tv
}

// textInputIsActive tells whether the text view of the window takes the
// keys (the view of the window doesn't take the first responder then)
func textInputIsActive(id int) bool {
	return inputMethodEnabled && textInputActive[id]
}

// SetTextInputActive makes the text view the first responder while the
// focus is in a text box, the view of the window otherwise. A composition
// going on is dropped: the text box it was for lost the focus.
func (c *nativeWindow) SetTextInputActive(active bool) {
	id := int(c.hwnd)
	tv, ok := textInputViews[id]
	if !ok || textInputActive[id] == active {
		return
	}
	textInputActive[id] = active
	win, ok := cocoaWindows[id]
	if !ok {
		return
	}
	if active {
		win.Send(selMakeFirstResponder, tv)
		return
	}
	if objc.Send[bool](tv, selHasMarkedText) {
		objc.Send[objc.ID](tv, selInputContext).Send(selDiscardMarkedText)
	}
	emptyTextInput(tv)
	delete(composing, tv)
	win.Send(selMakeFirstResponder, objc.Send[objc.ID](tv, selSuperview))
}

// xgTextInputKeyDown: the library first, then the input method
func xgTextInputKeyDown(self objc.ID, cmd objc.SEL, event objc.ID) {
	if objc.Send[bool](self, selHasMarkedText) {
		self.SendSuper(cmd, event)
		return
	}
	if wasTried(event) { // the window had the key with Cmd already
		emptyTextInput(self)
		return
	}
	id := wndID(objc.Send[objc.ID](self, selWindow))
	syncEventModifiers(id, event)
	if isEmojiKey(event) {
		// Emoji & Symbols, as AppKit's own item of the Edit menu: the
		// character picked comes to the text view (textDidChange)
		objc.ID(clsNSApplication).Send(selSharedApplication).Send(selOrderFrontCharPalette, objc.ID(0))
		return
	}
	if go_on_key_down(id, eventKey(event)) {
		emptyTextInput(self)
		return
	}
	flags := objc.Send[uint64](event, selModifierFlags)
	if flags&(nsEventModifierFlagCommand|nsEventModifierFlagControl) != 0 {
		emptyTextInput(self)
		return
	}
	self.SendSuper(cmd, event)
}

// macKeyCodeSpace is the key code of Space (kVK_Space)
const macKeyCodeSpace = 0x31

// isEmojiKey tells whether the event is Ctrl+Cmd+Space, the key of Emoji &
// Symbols. AppKit adds that item, with the key, to an Edit menu of the
// main menu only: the library's forms mostly have none there.
func isEmojiKey(event objc.ID) bool {
	const mods = nsEventModifierFlagCommand | nsEventModifierFlagControl | nsEventModifierFlagShift | nsEventModifierFlagOption
	flags := objc.Send[uint64](event, selModifierFlags) & mods
	return objc.Send[uint16](event, selKeyCode) == macKeyCodeSpace &&
		flags == nsEventModifierFlagCommand|nsEventModifierFlagControl
}

// emptyTextInput forgets the text kept in the text view: the library's caret may
// be elsewhere now
func emptyTextInput(tv objc.ID) {
	delete(textInputKept, tv)
	if objc.Send[int](objc.Send[objc.ID](tv, selString), selLength) > 0 {
		tv.Send(selSetString, goStringToNS(""))
	}
}

// emptyTextInputOf empties the text view of the window (see emptyTextInput);
// what is being composed is committed first
func emptyTextInputOf(id windowId) {
	if win, ok := hwnds[id]; ok {
		win.FinishComposition()
	}
	if tv, ok := textInputViews[int(id)]; ok {
		emptyTextInput(tv)
	}
}

// xgTextInputDidChange hands the text committed to the library
func xgTextInputDidChange(self objc.ID, _ objc.SEL, notification objc.ID) {
	tv := objc.Send[objc.ID](notification, selObject)
	if tv == 0 {
		return
	}
	takeTextInput(tv)
}

// takeTextInput hands the library what is in the text view
func takeTextInput(tv objc.ID) {
	if objc.Send[bool](tv, selHasMarkedText) {
		composing[tv] = true
		text, caret := markedText(tv)
		tellCompose(tv, text, caret)
		return
	}
	if composing[tv] {
		delete(composing, tv)
		tellCompose(tv, "", 0)
	}
	text := []rune(nsStringToGo(objc.Send[objc.ID](tv, selString)))
	kept := textInputKept[tv]
	same := 0
	for same < len(kept) && same < len(text) && kept[same] == text[same] {
		same++
	}
	id := wndID(objc.Send[objc.ID](tv, selWindow))
	// Replaced by the input method (an accent picked for the held key)
	for range kept[same:] {
		go_on_key_down(id, KeyBackspace)
		go_on_key_up(id, KeyBackspace)
	}
	for _, r := range text[same:] {
		if r == '\n' || r == '\r' || r == '\t' || utf16.IsSurrogate(r) {
			continue // the keys of these went to the library
		}
		go_on_char(id, int(r))
	}
	// The last character stays for the accents of a held key
	if len(text) > 1 {
		text = text[len(text)-1:]
		tv.Send(selSetString, goStringToNS(string(text)))
	}
	textInputKept[tv] = text
}

// xgTextInputSetMarked: the text being composed changed, which textDidChange:
// is not called for. The ranges (NSRange) come as their numbers; the second,
// what to replace, is left out: on amd64 it does not come in registers. It is
// what is selected, as the text view has no more than the last character.
func xgTextInputSetMarked(self objc.ID, cmd objc.SEL, text objc.ID, location, length uint) {
	objc.SendSuper[uintptr](self, cmd, markArgs(text, nsRange{location, length})...)
	takeTextInput(self)
}

// markArgs are the arguments of setMarkedText:selectedRange:replacementRange:
func markArgs(text objc.ID, selected nsRange) []any {
	const notFound = 1<<63 - 1
	args := []any{text, selected}
	if runtime.GOARCH == "amd64" {
		// The last range goes to the stack whole, as one register is left
		// for it; purego would part it. This takes the register.
		args = append(args, uintptr(0))
	}
	return append(args, nsRange{notFound, 0})
}

// composing are the text views with a text being composed
var composing = map[objc.ID]bool{}

// markedText is the text being composed, and the caret in it, in bytes
func markedText(tv objc.ID) (string, int) {
	all := utf16.Encode([]rune(nsStringToGo(objc.Send[objc.ID](tv, selString))))
	marked := objc.Send[nsRange](tv, selMarkedRange)
	from := min(marked.Location, uint(len(all)))
	to := from + min(marked.Length, uint(len(all))-from)
	at := min(max(objc.Send[nsRange](tv, selSelectedRange).Location, from), to)
	return string(utf16.Decode(all[from:to])), len(string(utf16.Decode(all[from:at])))
}

func tellCompose(tv objc.ID, text string, caret int) {
	win, ok := inputWindow(wndID(objc.Send[objc.ID](tv, selWindow)))
	if ok && win.onCompose != nil {
		win.onCompose(text, caret)
	}
}

// moveTextInput puts the hidden text view of the window at the caret: the
// input method shows its window by it
func (c *nativeWindow) moveTextInput() {
	tv, ok := textInputViews[int(c.hwnd)]
	if !ok {
		return
	}
	view := objc.Send[objc.ID](tv, selSuperview)
	if view == 0 {
		return
	}
	r := c.platform.textInputRect
	height := objc.Send[nsRect](view, selBounds).Size.Height
	// The view isn't flipped: y goes up from the bottom
	frame := nsRect{nsPoint{float64(r[0]), height - float64(r[1]+r[3])}, nsSize{1, float64(max(r[3], 1))}}
	tv.Send(selSetFrame, frame)
}

// forgetTextInput drops the text view of a closed window
func forgetTextInput(id int) {
	delete(textInputKept, textInputViews[id])
	delete(composing, textInputViews[id])
	delete(textInputViews, id)
	delete(textInputActive, id)
}

// FinishComposition commits the text being composed, as it is
func (c *nativeWindow) FinishComposition() {
	tv, ok := textInputViews[int(c.hwnd)]
	if !ok || !objc.Send[bool](tv, selHasMarkedText) {
		return
	}
	objc.Send[objc.ID](tv, selInputContext).Send(selDiscardMarkedText)
	tv.Send(selUnmarkText)
	takeTextInput(tv)
}
