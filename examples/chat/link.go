package chat

import (
	"errors"
	"net/url"

	"github.com/randstev/vgoui/ui"
)

// openLink opens a link of a message in the browser or the mail program.
// Whoever sent it chose the address: a file, or another scheme, could
// start a program, so only the web and mail are let through.
func openLink(link string) error {
	u, err := url.Parse(link)
	if err != nil {
		return err
	}
	switch {
	case (u.Scheme == "http" || u.Scheme == "https") && u.Host != "", u.Scheme == "mailto":
		return ui.OpenURL(link)
	}
	return errors.New("not a link to the web or to a mail address")
}
