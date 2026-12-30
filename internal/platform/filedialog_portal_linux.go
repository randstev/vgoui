package platform

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/godbus/dbus/v5"
)

// The file dialogs of the desktop portal (xdg-desktop-portal). It asks for a path by D-Bus and
// answers by a signal, once the user has chosen.

// portalFilter is a filter as the portal takes it: (sa(us))
type portalFilter struct {
	Name  string
	Globs []portalGlob
}

type portalGlob struct {
	Kind uint32 // 0: a pattern
	Glob string
}

func portalOptions(dir, name string, filters []FileDialogFilter, multiple, folder bool) map[string]dbus.Variant {
	all := map[string]dbus.Variant{"modal": dbus.MakeVariant(true)}
	if multiple {
		all["multiple"] = dbus.MakeVariant(true)
	}
	if folder {
		all["directory"] = dbus.MakeVariant(true)
	}
	if name != "" {
		all["current_name"] = dbus.MakeVariant(name)
	}
	if dir != "" {
		if abs, err := filepath.Abs(dir); err == nil {
			all["current_folder"] = dbus.MakeVariant(append([]byte(abs), 0))
		}
	}
	var fs []portalFilter
	for _, f := range filters {
		p := portalFilter{Name: f.DisplayName}
		if p.Name == "" {
			p.Name = strings.Join(f.Patterns, " ")
		}
		for _, glob := range f.Patterns {
			p.Globs = append(p.Globs, portalGlob{0, glob})
		}
		if len(p.Globs) > 0 {
			fs = append(fs, p)
		}
	}
	if len(fs) > 0 {
		all["filters"] = dbus.MakeVariant(fs)
	}
	return all
}

const portalStartTime = 10 * time.Second

var (
	errNoPortal        = errors.New("platform: the desktop portal does not answer")
	errPortalCancelled = errors.New("platform: cancelled")
)

// portalParent is a window as the portal has it, for its dialog to be over
func portalParent(w Window) string {
	p, ok := w.(*nativeWindow)
	if !ok || p == nil || p.platform.closed {
		return ""
	}
	if p.platform.wl == nil {
		return "x11:" + strconv.FormatUint(uint64(p.platform.window), 16)
	}
	if h := p.platform.wl.handle; h != "" {
		return "wayland:" + h
	}
	return ""
}

// portalRequest makes a request that the user answers in a dialog, and
// waits; not on the UI thread. args makes the arguments of the method,
// "Interface.Method", with the options in them.
func portalRequest(method string, args func(options map[string]dbus.Variant) []any) (map[string]dbus.Variant, error) {
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		return nil, errNoPortal
	}
	defer conn.Close()
	// The answer may come before the call returns: its path is made up here
	var b [8]byte
	rand.Read(b[:])
	token := "vgoui" + hex.EncodeToString(b[:])
	sender := strings.ReplaceAll(strings.TrimPrefix(conn.Names()[0], ":"), ".", "_")
	path := dbus.ObjectPath("/org/freedesktop/portal/desktop/request/" + sender + "/" + token)
	const request = "org.freedesktop.portal.Request"
	ch := make(chan *dbus.Signal, 8)
	conn.Signal(ch)
	if err := conn.AddMatchSignal(dbus.WithMatchInterface(request), dbus.WithMatchMember("Response")); err != nil {
		return nil, errNoPortal
	}
	var handle dbus.ObjectPath
	// (the service may have to be started)
	ctx, cancel := context.WithTimeout(context.Background(), portalStartTime)
	defer cancel()
	options := map[string]dbus.Variant{"handle_token": dbus.MakeVariant(token)}
	err = conn.Object(portalName, portalPath).
		CallWithContext(ctx, "org.freedesktop.portal."+method, 0, args(options)...).Store(&handle)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", errNoPortal, err)
	}
	for s := range ch {
		if s.Name == request+".Response" && (s.Path == handle || s.Path == path) {
			return portalAnswer(s.Body)
		}
	}
	return nil, errNoPortal // the bus is gone
}

// portalAnswer is what the user answered
func portalAnswer(body []any) (map[string]dbus.Variant, error) {
	if len(body) < 2 {
		return nil, errNoPortal
	}
	// 1: cancelled; 2: ended in some other way, as by the cross of its window
	if code, ok := body[0].(uint32); !ok || code != 0 {
		return nil, errPortalCancelled
	}
	results, ok := body[1].(map[string]dbus.Variant)
	if !ok {
		return nil, errNoPortal
	}
	return results, nil
}

// portalFiles shows a file dialog and waits; none: cancelled
func portalFiles(method, parent, title string, options map[string]dbus.Variant) ([]string, error) {
	results, err := portalRequest("FileChooser."+method, func(all map[string]dbus.Variant) []any {
		maps.Copy(all, options)
		return []any{parent, title, all}
	})
	switch {
	case errors.Is(err, errPortalCancelled):
		return nil, nil
	case err != nil:
		return nil, fmt.Errorf("%w: %v", ErrNoFileDialog, err)
	}
	uris, _ := results["uris"].Value().([]string)
	return parseURIList(strings.Join(uris, "\n")), nil
}

// onePath is the first of the paths
func onePath(paths []string, err error) (string, error) {
	if len(paths) == 0 {
		return "", err
	}
	return paths[0], err
}
