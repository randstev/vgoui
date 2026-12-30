//go:build linux
// +build linux

package platform

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
)

// openFileDialog shells out to the desktop's own file-picker helper: zenity
// (GTK/GNOME) or kdialog (Qt/KDE), the one of the running desktop first.
// Neither X11 nor GTK is otherwise linked into this package, so this avoids
// pulling in a GTK build dependency just to draw a dialog — it reuses
// whichever one the running desktop already ships.
//
// The dialog is modal over parent: the parent gets no keyboard or mouse
// input while it is open (as for a dialog of ShowModal), and kdialog is
// made transient for it. But first, elsewhere than in KDE, the desktop portal
// is asked: zenity 4 goes there itself, and loses the window and the folder
// on the way.
func openFileDialog(parent Window, opts OpenFileDialogOptions) ([]string, error) {
	var res []string
	err := withHelper(parent, func(kind, bin string, attach []string) (err error) {
		switch kind {
		case "kdialog":
			res, err = openFileDialogKdialog(bin, opts, attach)
		case "portal":
			res, err = portalFiles("OpenFile", bin, opts.Title, portalOptions(opts.DefaultDirectory, "", opts.Filters, opts.AllowMultiple, false))
		default:
			res, err = openFileDialogZenity(bin, opts)
		}
		return
	})
	return res, err
}

func saveFileDialog(parent Window, opts SaveFileDialogOptions) (string, error) {
	var res string
	err := withHelper(parent, func(kind, bin string, attach []string) (err error) {
		switch kind {
		case "kdialog":
			res, err = saveFileDialogKdialog(bin, opts, attach)
		case "portal":
			res, err = onePath(portalFiles("SaveFile", bin, opts.Title, portalOptions(opts.DefaultDirectory, opts.DefaultFileName, opts.Filters, false, false)))
		default:
			res, err = saveFileDialogZenity(bin, opts)
		}
		return
	})
	return res, err
}

func selectDirectoryDialog(parent Window, opts SelectDirectoryDialogOptions) (string, error) {
	var res string
	err := withHelper(parent, func(kind, bin string, attach []string) (err error) {
		switch kind {
		case "kdialog":
			res, err = selectDirectoryDialogKdialog(bin, opts, attach)
		case "portal":
			res, err = onePath(portalFiles("OpenFile", bin, opts.Title, portalOptions(opts.DefaultDirectory, "", nil, false, true)))
		default:
			res, err = selectDirectoryDialogZenity(bin, opts)
		}
		return
	})
	return res, err
}

// withHelper runs a dialog by the helper of the desktop (kdialog first on
// KDE, else the portal first), modal over parent: its input is dropped for as
// long as the helper runs (the modalChildCount of ShowModal)
func withHelper(parent Window, run func(kind, bin string, attach []string) error) error {
	kinds := []string{"portal", "zenity", "kdialog"}
	if strings.Contains(strings.ToUpper(os.Getenv("XDG_CURRENT_DESKTOP")), "KDE") {
		kinds = []string{"kdialog", "portal", "zenity"}
	}
	var attach []string
	if p, ok := parent.(*nativeWindow); ok && p != nil {
		attach = kdialogAttach(p)
		atomic.AddInt32(&p.platform.modalChildCount, 1)
		defer atomic.AddInt32(&p.platform.modalChildCount, -1)
	}
	owner := portalParent(parent)
	for _, kind := range kinds {
		if kind == "portal" {
			if err := serving(func() error { return run(kind, owner, nil) }); !errors.Is(err, ErrNoFileDialog) {
				return err
			}
			continue
		}
		if bin, err := exec.LookPath(kind); err == nil {
			return serving(func() error { return run(kind, bin, attach) })
		}
	}
	return ErrNoFileDialog
}

// serving runs f, which waits for a helper, with the event loop going on:
// the windows are painted, and the presses on the one that waits are
// dropped rather than kept for later
func serving(f func() error) error {
	if !isUIThread() {
		return f()
	}
	var err error
	var ended atomic.Bool
	go func() {
		err = f()
		ended.Store(true)
		wakeUIThread()
	}()
	runLoopUntil(ended.Load)
	return err
}

// kdialogAttach are the arguments that make a kdialog transient for a
// window and place it in its middle: the window manager places a dialog of
// a foreign window where it likes, on another screen too
func kdialogAttach(p *nativeWindow) []string {
	if p.platform.wl != nil {
		return nil // a window of another program has no number
	}
	args := []string{"--attach", strconv.FormatUint(uint64(p.platform.window), 10)}
	if geo := centeredOver(p); geo != "" {
		args = append(args, "--geometry", geo)
	}
	return args
}

// centeredOver is the geometry WxH+X+Y of a dialog in the middle of a window
func centeredOver(p *nativeWindow) string {
	px, py := p.Pos()
	pw, ph := p.Size()
	if pw <= 0 || ph <= 0 {
		return ""
	}
	w, h := min(900, pw-40), min(620, ph-40)
	if w < 400 || h < 300 {
		return ""
	}
	return fmt.Sprintf("%dx%d+%d+%d", w, h, px+(pw-w)/2, py+(ph-h)/2)
}

func openFileDialogZenity(bin string, opts OpenFileDialogOptions) ([]string, error) {
	args := []string{"--file-selection"}

	if opts.Title != "" {
		args = append(args, "--title="+opts.Title)
	}
	if opts.DefaultDirectory != "" {
		args = append(args, "--filename="+withTrailingSlash(opts.DefaultDirectory))
	}
	if opts.AllowMultiple {
		args = append(args, "--multiple", "--separator=\n")
	}
	args = append(args, zenityFilterArgs(opts.Filters)...)

	out, err := runDialog(bin, args...)
	if err != nil {
		return nil, err
	}
	return splitDialogOutput(out), nil
}

func openFileDialogKdialog(bin string, opts OpenFileDialogOptions, attach []string) ([]string, error) {
	args := append([]string(nil), attach...)
	if opts.AllowMultiple {
		args = append(args, "--multiple", "--separate-output")
	}
	args = append(args, "--getopenfilename")

	args = append(args, kdialogDir(opts.DefaultDirectory))
	args = append(args, kdialogFilterArgs(opts.Filters)...)
	if opts.Title != "" {
		args = append(args, "--title", opts.Title)
	}

	out, err := runDialog(bin, args...)
	if err != nil {
		return nil, err
	}
	return splitDialogOutput(out), nil
}

func saveFileDialogZenity(bin string, opts SaveFileDialogOptions) (string, error) {
	args := []string{"--file-selection", "--save", "--confirm-overwrite"}

	if opts.Title != "" {
		args = append(args, "--title="+opts.Title)
	}
	if path := joinDirAndName(opts.DefaultDirectory, opts.DefaultFileName); path != "" {
		args = append(args, "--filename="+path)
	}
	args = append(args, zenityFilterArgs(opts.Filters)...)

	return runDialog(bin, args...)
}

func saveFileDialogKdialog(bin string, opts SaveFileDialogOptions, attach []string) (string, error) {
	// kdialog takes the name only from an absolute path: "./name" opens the
	// folder with the name empty
	dir := opts.DefaultDirectory
	if dir == "" {
		dir = "."
	}
	if abs, err := filepath.Abs(dir); err == nil {
		dir = abs
	}
	path := joinDirAndName(dir, opts.DefaultFileName)

	args := append(append([]string(nil), attach...), "--getsavefilename", path)
	args = append(args, kdialogFilterArgs(opts.Filters)...)
	if opts.Title != "" {
		args = append(args, "--title", opts.Title)
	}

	return runDialog(bin, args...)
}

func selectDirectoryDialogZenity(bin string, opts SelectDirectoryDialogOptions) (string, error) {
	args := []string{"--file-selection", "--directory"}

	if opts.Title != "" {
		args = append(args, "--title="+opts.Title)
	}
	if opts.DefaultDirectory != "" {
		args = append(args, "--filename="+withTrailingSlash(opts.DefaultDirectory))
	}

	return runDialog(bin, args...)
}

func selectDirectoryDialogKdialog(bin string, opts SelectDirectoryDialogOptions, attach []string) (string, error) {
	args := append(append([]string(nil), attach...), "--getexistingdirectory", kdialogDir(opts.DefaultDirectory))
	if opts.Title != "" {
		args = append(args, "--title", opts.Title)
	}

	return runDialog(bin, args...)
}

// runDialog runs a dialog-helper command and returns its trimmed stdout. A
// user-cancelled dialog (both zenity and kdialog exit 1 in that case) is
// reported as ("", nil) rather than an error.
func runDialog(bin string, args ...string) (string, error) {
	var out bytes.Buffer
	cmd := exec.Command(bin, args...)
	cmd.Stdout = &out
	if err := cmd.Run(); err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok && exitErr.ExitCode() == 1 {
			return "", nil
		}
		return "", err
	}
	return strings.TrimRight(out.String(), "\n"), nil
}

// kdialogDir is the folder kdialog starts in, as an argument it takes
// for a folder: "-x" would be one of its options
func kdialogDir(dir string) string {
	if dir == "" {
		return "."
	}
	if strings.HasPrefix(dir, "-") {
		return "./" + dir
	}
	return dir
}

func splitDialogOutput(s string) []string {
	if s == "" {
		return nil
	}
	return strings.Split(s, "\n")
}

func withTrailingSlash(dir string) string {
	if !strings.HasSuffix(dir, "/") {
		return dir + "/"
	}
	return dir
}

func joinDirAndName(dir, name string) string {
	if dir == "" {
		return name
	}
	return withTrailingSlash(dir) + name
}

// filterName is the name of a filter without what divides it from the
// patterns and the filters from each other
func filterName(name string) string {
	return strings.Join(strings.FieldsFunc(name, func(r rune) bool { return r == '|' || r == '\n' }), "/")
}

func zenityFilterArgs(filters []FileDialogFilter) []string {
	args := make([]string, 0, len(filters))
	for _, f := range filters {
		filter := strings.Join(f.Patterns, " ")
		if f.DisplayName != "" {
			filter = filterName(f.DisplayName) + " | " + filter
		}
		args = append(args, "--file-filter="+filter)
	}
	return args
}

func kdialogFilterArgs(filters []FileDialogFilter) []string {
	if len(filters) == 0 {
		return nil
	}
	parts := make([]string, 0, len(filters))
	for _, f := range filters {
		parts = append(parts, strings.Join(f.Patterns, " ")+"|"+filterName(f.DisplayName))
	}
	return []string{strings.Join(parts, "\n")}
}
