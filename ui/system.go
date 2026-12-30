package ui

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"io"
	"math"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"time"

	"github.com/randstev/vgoui/internal/platform"
)

// What the desktop gives a program besides windows: the tray, the
// notifications, keys pressed in other programs, the browser, the theme...

// ErrNotSupported is returned where the system has no such thing
var ErrNotSupported = platform.ErrNotSupported

// --- The tray -----------------------------------------------------------------

// Tray is an icon in the system's tray: the notification area of the
// taskbar, the menu bar of a Mac
type Tray struct{ t platform.TrayIcon }

// TrayItem is an item of the menu of a tray icon
type TrayItem struct {
	Text     string // "" : a line between the items
	OnClick  func() // on the UI thread
	Disabled bool
	Check    bool // shows a check mark when Checked
	Checked  bool
	Items    []TrayItem // makes it a submenu
}

// NewTray puts an icon in the tray. The program goes on while a window is
// open: one that lives in the tray hides its window instead of closing it
// (Options.OnClose, Ctx.Hide, Ctx.Show).
func NewTray(icon image.Image, tooltip string) (*Tray, error) {
	p, err := platform.CreateTrayIcon()
	if err != nil {
		return nil, err
	}
	t := &Tray{p}
	if icon != nil {
		t.SetIcon(icon)
	}
	t.SetTooltip(tooltip)
	return t, nil
}

// SetIcon changes the picture
func (t *Tray) SetIcon(icon image.Image) {
	if icon != nil {
		platform.RunOnUIThread(func() { t.t.SetIcon(toRGBA(icon)) })
	}
}

// SetTooltip changes the text shown when the pointer rests on the icon
func (t *Tray) SetTooltip(text string) { platform.RunOnUIThread(func() { t.t.SetTooltip(text) }) }

// SetMenu sets the menu of the right button (on a Mac, of any)
func (t *Tray) SetMenu(items ...TrayItem) {
	platform.RunOnUIThread(func() { t.t.SetMenu(trayItems(items)) })
}

// OnClick sets what a click with the left button does; on the UI thread
func (t *Tray) OnClick(f func()) { platform.RunOnUIThread(func() { t.t.OnClick(f) }) }

// Close takes the icon away
func (t *Tray) Close() { platform.RunOnUIThread(t.t.Close) }

func trayItems(items []TrayItem) []platform.TrayMenuItem {
	out := make([]platform.TrayMenuItem, len(items))
	for i, it := range items {
		out[i] = platform.TrayMenuItem{Text: it.Text, OnClick: it.OnClick, Disabled: it.Disabled, Separator: it.Text == "",
			Checkable: it.Check, Checked: it.Checked}
		if len(it.Items) > 0 {
			out[i].Items = trayItems(it.Items)
		}
	}
	return out
}

func toRGBA(img image.Image) *image.RGBA {
	b := img.Bounds()
	if m, ok := img.(*image.RGBA); ok && b.Min == (image.Point{}) {
		return m
	}
	m := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(m, m.Rect, img, b.Min, draw.Src)
	return m
}

// --- The desktop ----------------------------------------------------------------

// Notify shows a notification of the system; onClick (may be nil) runs on
// the UI thread when the user clicks it, where the system tells that
func Notify(title, text string, onClick func()) error { return platform.Notify(title, text, onClick) }

// ErrHotkeyTaken is returned by Hotkey when another program has the key
var ErrHotkeyTaken = platform.ErrHotkeyTaken

// Hotkey runs f on the UI thread when the key is pressed with the
// modifiers in any program, until stop is called
func Hotkey(key Key, mods Mods, f func()) (stop func(), err error) {
	return platform.RegisterHotkey(mods, key, f)
}

// OpenURL opens an address or a file in the program the user has for it. It
// may start a program: check the scheme of a link that came from others.
func OpenURL(target string) error { return platform.OpenURL(target) }

// RevealFile shows the file in the system's file manager
func RevealFile(path string) error { return platform.RevealFile(path) }

// SetAutostart starts the program with the user's session, with the
// arguments, or no more; name tells it from the other programs
func SetAutostart(name string, on bool, args ...string) error {
	return platform.SetAutostart(name, on, args...)
}

// Autostart tells whether the program starts with the session
func Autostart(name string) bool { return platform.Autostart(name) }

// KeepAwake keeps the computer and its screen from sleeping
func KeepAwake(on bool) error { return platform.KeepAwake(on) }

// SystemLanguage is the language of the desktop, like "en-US"; "" if unknown
func SystemLanguage() string { return platform.SystemLanguage() }

// SystemDark tells whether the desktop's theme is dark
func SystemDark() bool { return platform.SystemDark() }

// SystemTheme is LightTheme or DarkTheme, as the desktop's is, or one of
// the colours of its high contrast theme
func SystemTheme() Theme {
	if hc, ok := platform.SystemHighContrast(); ok {
		return highContrastTheme(hc)
	}
	if SystemDark() {
		return DarkTheme()
	}
	return LightTheme()
}

// Screen is a monitor, in logical pixels
type Screen struct {
	Bounds  image.Rectangle
	Work    image.Rectangle // without the taskbar
	Scale   float64
	Primary bool
}

// Screens are the monitors, the primary one first
func Screens() []Screen {
	var out []Screen
	for _, s := range platform.Screens() {
		out = append(out, Screen(s))
	}
	return out
}

// FollowSystemTheme makes the window's theme the desktop's, now and when
// the user changes that, until SetTheme or FollowSystemTheme(false)
func (c *Ctx) FollowSystemTheme(on bool) {
	if c.unfollow != nil {
		c.unfollow()
		c.unfollow = nil
	}
	if !on {
		return
	}
	c.applyTheme(c.systemTheme())
	c.unfollow = platform.OnSystemTheme(func() {
		t := c.systemTheme()
		if c.closed || t == c.theme {
			return
		}
		c.applyTheme(t)
		c.Wake()
	})
}

func (c *Ctx) systemTheme() Theme {
	t := SystemTheme()
	if c.opts.Adjust != nil {
		t = c.opts.Adjust(t)
	}
	return t
}

// --- The window --------------------------------------------------------------------

// Hide hides the window: it stays open, view goes on running for Wake
func (c *Ctx) Hide() {
	c.hidden = true
	c.hidePopouts()
	c.win.Hide()
}

// Show shows a hidden or minimized window again, above the others
func (c *Ctx) Show() {
	c.hidden = false
	c.win.Show()
	c.Wake()
}

// Minimize makes the window a button of the taskbar
func (c *Ctx) Minimize() { c.win.MinimizeWindow() }

// Maximize fills the screen with the window
func (c *Ctx) Maximize() { c.win.MaximizeWindow() }

// Restore brings a minimized or maximized window to its own size
func (c *Ctx) Restore() { c.win.RestoreWindow() }

// Maximized tells whether the window is maximized
func (c *Ctx) Maximized() bool { return c.win.IsMaximized() }

// SetFullscreen covers the whole screen with the window, without its frame
func (c *Ctx) SetFullscreen(on bool) { c.win.SetFullscreen(on) }

// Fullscreen tells whether the window covers the whole screen
func (c *Ctx) Fullscreen() bool { return c.win.IsFullscreen() }

// SetAlwaysOnTop keeps the window above the other programs' windows
func (c *Ctx) SetAlwaysOnTop(on bool) {
	c.onTop = on
	c.win.SetAlwaysOnTop(on)
	for _, d := range c.dialogWins {
		d.win.SetAlwaysOnTop(on)
	}
}

// SetOpacity makes the whole window see-through, 0..1
func (c *Ctx) SetOpacity(a float64) { c.win.SetOpacity(a) }

// SetTaskbarProgress shows how much of a task is done on the window's
// button of the taskbar, 0..1; a negative number: nothing. Where the system
// has no such thing it does nothing.
func (c *Ctx) SetTaskbarProgress(frac float64) { c.win.SetProgress(frac) }

// SetBadge shows a short text on the program's icon: the unread messages,
// in the dock of a Mac, over the window's button in the taskbar of Windows
// (a red circle; there a number above 99 is "99+"); "" takes it away.
// Where the system has no such thing it does nothing. It may be called in
// every run.
func (c *Ctx) SetBadge(text string) {
	if text == c.badge {
		return
	}
	c.badge = text
	var icon *image.RGBA
	if text != "" && runtime.GOOS == "windows" {
		s := text
		if n, err := strconv.Atoi(text); err == nil && n > 99 {
			s = "99+"
		}
		icon = DrawImage(16, 16, c.scale, func(p *Painter) {
			p.Circle(8, 8, 8, color.NRGBA{0xE0, 0x2F, 0x2F, 255})
			size := 11.0
			if len([]rune(s)) > 2 {
				size = 7
			}
			w, h := p.MeasureText(s, Bold, size)
			p.TextStyle(8-w/2, 8-h/2, s, color.NRGBA{255, 255, 255, 255}, Bold, size)
		})
	}
	c.win.SetBadge(text, icon)
}

// RequestAttention flashes the window's button in the taskbar
func (c *Ctx) RequestAttention() { c.win.RequestAttention() }

// Beep plays the system's sound of a mistake
func (c *Ctx) Beep() { c.win.Beep() }

// MoveWindow moves the window to (x, y) of the screen
func (c *Ctx) MoveWindow(x, y int) { c.win.Move(x, y) }

// ResizeWindow makes the window's content w x h logical pixels
func (c *Ctx) ResizeWindow(w, h int) { rawWin(c.win).Resize(w, h) }

// WindowPos is where the window is on the screen
func (c *Ctx) WindowPos() (x, y int) { return c.win.Pos() }

// Active tells whether the window has the keyboard
func (c *Ctx) Active() bool { return !c.inactive }

// DragFiles drags files from the window to other programs; call it while
// the left button is held on what stands for them. done (may be nil) tells
// whether they were taken.
func (c *Ctx) DragFiles(paths []string, done func(taken bool)) {
	c.after(func() {
		c.active = 0 // the release goes to the other program
		c.inputWin().StartFileDrag(paths, func(_ platform.DragEffect, dropped bool) {
			if done != nil {
				done(dropped)
			}
			c.Wake()
		})
	})
}

// windowPlace is what Options.Remember keeps
type windowPlace struct {
	X, Y, W, H int
	Maximized  bool
	Zoom       float64 `json:",omitempty"`
	// Placeless: X and Y are not known, the window was never anywhere but
	// where nobody tells the place of a window (Wayland)
	Placeless bool `json:",omitempty"`
}

// placeKnown tells whether the system tells where a window is
func (c *Ctx) placeKnown() bool {
	w, ok := rawWin(c.win).(interface{ PlaceKnown() bool })
	return !ok || w.PlaceKnown()
}

func placeFile(name string) string {
	dir, err := os.UserConfigDir()
	if err != nil || name == "" {
		return ""
	}
	return filepath.Join(dir, name, "window.json")
}

// restorePlace puts the window where it was when it was closed, if that
// is still on a screen
func (c *Ctx) restorePlace() {
	data, err := os.ReadFile(placeFile(c.opts.Remember))
	var p windowPlace
	// the file may be damaged: a size no screen has would be a window
	// of gigabytes where the system doesn't bound it (Wayland)
	if err != nil || json.Unmarshal(data, &p) != nil || p.W < 50 || p.H < 50 || p.W > 1<<14 || p.H > 1<<14 {
		return
	}
	if p.Zoom > 0 {
		c.SetZoom(p.Zoom)
	}
	if p.Placeless || !c.placeKnown() { // the size alone
		rawWin(c.win).Resize(p.W, p.H)
		if !c.placeKnown() {
			c.winPlace = p // the place is kept for where it is known
		}
		if p.Maximized {
			c.win.MaximizeWindow()
		}
		return
	}
	for _, s := range platform.Screens() {
		in := image.Rect(p.X, p.Y, p.X+p.W, p.Y+p.H).Intersect(s.Work)
		if in.Dx() >= 80 && in.Dy() >= 40 && p.Y >= s.Work.Min.Y-10 {
			rawWin(c.win).Resize(p.W, p.H)
			c.win.Move(p.X, p.Y)
			c.winPlace = p
			break
		}
	}
	if p.Maximized {
		c.win.MaximizeWindow()
	}
}

// notePlace follows the window's own place: not that of a maximized one
func (c *Ctx) notePlace() {
	if c.opts.Remember == "" || c.closed || c.win.IsMaximized() || c.win.IsFullscreen() {
		return
	}
	x, y := c.win.Pos()
	w, h := rawWin(c.win).Size()
	if w >= 50 && h >= 50 && x > -30000 { // Windows puts a minimized window at -32000
		p := windowPlace{X: x, Y: y, W: w, H: h}
		if old := c.winPlace; !c.placeKnown() {
			p.X, p.Y = old.X, old.Y
			p.Placeless = old.Placeless || old.W == 0
		}
		c.winPlace = p
	}
}

func (c *Ctx) savePlace() {
	name := placeFile(c.opts.Remember)
	if name == "" || c.winPlace.W == 0 {
		return
	}
	p := c.winPlace
	p.Maximized = c.win.IsMaximized()
	if c.zoom != 1 {
		p.Zoom = c.zoom
	}
	data, _ := json.Marshal(p)
	if os.MkdirAll(filepath.Dir(name), 0o755) == nil {
		os.WriteFile(name, data, 0o644)
	}
}

// --- The clipboard ------------------------------------------------------------------

// SetClipboardImage puts a picture on the clipboard
func SetClipboardImage(img image.Image) error {
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		return err
	}
	return platform.ClipboardSet([]platform.ClipboardItem{{MIME: platform.MIMEPNG, Data: b.Bytes()}})
}

// ClipboardImage is the picture on the clipboard, nil if there is none
func ClipboardImage() (image.Image, error) {
	data, ok, err := platform.ClipboardGet(platform.MIMEPNG)
	if err != nil || !ok {
		return nil, err
	}
	return platform.DecodeClipboardPNG(data)
}

// --- One copy of the program ------------------------------------------------------------

// SingleInstance keeps one copy of the program running. Call it first in
// main: false means that another copy runs and has been given the
// arguments of this one, which should just return. In the running copy
// other gets them, on the UI thread: to open the files, to show the window.
// id is the program's own name.
func SingleInstance(id string, other func(args []string)) bool {
	sum := sha256.Sum256([]byte(id))
	dir, err := os.UserCacheDir()
	if err != nil {
		// The temporary folder is shared: a folder of the user's own in it,
		// not one another user made (which would be his, or open to all)
		dir = filepath.Join(os.TempDir(), "vgoui-"+strconv.Itoa(os.Getuid()))
		os.Mkdir(dir, 0o700)
		if fi, err := os.Lstat(dir); err != nil || !fi.IsDir() || !ownDir(fi) {
			return true
		}
	}
	name := filepath.Join(dir, "one-"+hex.EncodeToString(sum[:8])+".sock")
	if conn, err := net.DialTimeout("unix", name, time.Second); err == nil {
		defer conn.Close()
		conn.SetDeadline(time.Now().Add(3 * time.Second))
		args := os.Args[1:]
		if args == nil {
			args = []string{}
		}
		var ok bool
		if json.NewEncoder(conn).Encode(args) == nil && json.NewDecoder(conn).Decode(&ok) == nil {
			return false
		}
		return true // it hangs: this copy works on its own
	}
	os.MkdirAll(dir, 0o700)
	os.Remove(name) // of a copy that crashed
	l, err := net.Listen("unix", name)
	if err != nil {
		return true
	}
	os.Chmod(name, 0o600)
	go func() {
		for {
			conn, err := l.Accept()
			if err != nil {
				if errors.Is(err, net.ErrClosed) {
					return
				}
				time.Sleep(100 * time.Millisecond)
				continue
			}
			var args []string
			conn.SetDeadline(time.Now().Add(3 * time.Second))
			// the arguments of a command line: not the memory of the program
			if json.NewDecoder(io.LimitReader(conn, 1<<20)).Decode(&args) == nil {
				json.NewEncoder(conn).Encode(true)
				if other != nil {
					Post(func() { other(args) })
				}
			}
			conn.Close()
		}
	}()
	return true
}

// --- Drawing without a window -----------------------------------------------------------

// DrawImage draws what f paints on a transparent picture of w x h logical
// pixels at the scale: an exported drawing, an icon. Any goroutine.
func DrawImage(w, h, scale float64, f func(p *Painter)) *image.RGBA {
	if !(scale > 0) || math.IsInf(scale, 0) {
		scale = 1
	}
	px := func(v float64) int { // NaN, Inf, a negative or absurd size: one pixel
		if v = v*scale + 0.5; v >= 1 && v < 1<<20 {
			return int(v)
		}
		return 1
	}
	img := image.NewRGBA(image.Rect(0, 0, px(w), px(h)))
	drawOn(img, w, h, scale, f)
	return img
}

// DrawOn draws what f paints over the picture, a logical pixel to a pixel,
// and returns the rectangle it touched: for ImageChanged when the picture
// is shown.
func DrawOn(img *image.RGBA, f func(p *Painter)) image.Rectangle {
	if img.Rect.Min != (image.Point{}) { // the same pixels from (0, 0)
		at := img.Rect.Min
		o := *img
		o.Rect = o.Rect.Sub(at)
		return DrawOn(&o, func(p *Painter) {
			p.Translate(float64(-at.X), float64(-at.Y))
			f(p)
		}).Add(at)
	}
	return drawOn(img, float64(img.Rect.Dx()), float64(img.Rect.Dy()), 1, f)
}

func drawOn(img *image.RGBA, w, h, scale float64, f func(p *Painter)) image.Rectangle {
	c := &Ctx{theme: LightTheme(), scale: scale, paints: 1,
		fonts: &fonts{faces: map[faceKey]*richFace{}, widths: map[widthKey]float64{}}}
	p := &Painter{}
	p.reset(c)
	p.state = &canvasState{}
	p.w, p.h = w, h
	p.clip = image.Rect(0, 0, int(w+1), int(h+1))
	f(p)
	dl := &displayList{}
	dp := &painter{c: c, dl: dl, scale: scale, bound: img.Rect}
	c.paintOps(dp, p.ops, image.Point{}, p.clip)
	cv := &canvas{img: img, clip: img.Rect}
	c.drawItems(cv, dl.items, img.Rect, scale)
	var r image.Rectangle
	for i := range dl.items {
		r = r.Union(dl.items[i].box)
	}
	return r
}

// ErrPrintCanceled is given to Print's done when the user cancelled
var ErrPrintCanceled = platform.ErrPrintCanceled

// Print asks the user for a printer with the system's dialog and prints.
// pages tells how many pages there are on paper of w x h (in 1/96 inch, as
// logical pixels); draw draws one, from 0. done (may be nil) gets the
// result, on the UI thread.
func (c *Ctx) Print(title string, pages func(w, h float64) int, draw func(page int, p *Painter), done func(error)) {
	c.after(func() {
		err := platform.PrintWithDialog(rawWin(c.inputWin()), platform.PrintRequest{
			Title:  title,
			MaxDPI: 300,
			PageCount: func(w, h int, dpi float64) int {
				return pages(float64(w)*96/dpi, float64(h)*96/dpi)
			},
			Render: func(page, w, h int, dpi float64) *image.RGBA {
				pw, ph := float64(w)*96/dpi, float64(h)*96/dpi
				return DrawImage(pw, ph, dpi/96, func(p *Painter) {
					p.Rect(0, 0, pw, ph, 0, rgb(0xFFFFFF))
					draw(page, p)
				})
			},
		})
		if done != nil {
			done(err)
		}
	})
}
