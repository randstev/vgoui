package examples

import (
	"context"
	"image"
	"image/color"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/randstev/vgoui/ui"
)

// Thumbnails tells Run to make the pictures of its cards by running its own
// program with -shot (as main does); without it the cards show a drawing
var Thumbnails bool

// a section of the gallery
type section struct {
	name  string
	icon  ui.Icon
	color color.NRGBA
}

var sections = []section{
	{"Apps", ui.IconMessage, color.NRGBA{0x2F, 0x7C, 0xF6, 255}},
	{"Data", ui.IconGrid, color.NRGBA{0x1F, 0x93, 0x6E, 255}},
	{"Graphics", ui.IconPen, color.NRGBA{0xD8, 0x6A, 0x1E, 255}},
	{"Basics", ui.IconList, color.NRGBA{0x7B, 0x4F, 0xD0, 255}},
	{"System", ui.IconSettings, color.NRGBA{0x5B, 0x6B, 0x7C, 255}},
}

// sectionOf is where an example is shown
var sectionOf = map[string]int{
	"chat": 0, "mail": 0, "kanban": 0, "ide": 0, "editor": 0, "notes": 0, "tasks": 0,
	"data": 1, "charts": 1, "logs": 1, "files": 1,
	"paint": 2, "cad": 2, "photos": 2, "scene": 2,
	"hello": 3, "showcase": 3, "wizard": 3, "widgets": 3,
	"desktop": 4,
}

// rank puts the bigger examples of a section first
var rank = map[string]int{"chat": -7, "mail": -6, "kanban": -5, "ide": -4, "charts": -3, "photos": -3, "logs": -2, "showcase": -2, "wizard": -1}

// iconOf is the icon of an example's drawing while its picture is made
var iconOf = map[string]ui.Icon{
	"chat": ui.IconMessage, "mail": ui.IconMail, "kanban": ui.IconGrid, "ide": ui.IconText, "editor": ui.IconEdit,
	"notes": ui.IconFile, "tasks": ui.IconCheck, "data": ui.IconList, "charts": ui.IconZoomIn, "logs": ui.IconList,
	"files": ui.IconFolder, "paint": ui.IconPen, "cad": ui.IconRuler, "photos": ui.IconImage, "scene": ui.IconLayers,
	"hello": ui.IconUser, "showcase": ui.IconStar, "wizard": ui.IconCheck, "desktop": ui.IconSettings,
	"widgets": ui.IconTag,
}

// launcher is the window that opens the examples
type launcher struct {
	query   string
	section int // 0 all, else sections[section-1]
	dark    bool
	thumbs  map[string]image.Image // by name, and "-dark" after it in the dark
	shot    map[bool]bool          // the themes whose pictures are made or being made
	drawn   map[string]image.Image // the drawings, while there is no picture
	focus   int                    // the card to give the focus, -1 none
	started bool
	open    func(a *App) // opens an example: a window of its own
}

func newLauncher() *launcher {
	return &launcher{thumbs: map[string]image.Image{}, drawn: map[string]image.Image{}, shot: map[bool]bool{}, focus: -1,
		open: func(a *App) { ui.Post(func() { ui.Open(a.Options, a.New()) }) }}
}

// Run opens the gallery of the examples: a card for each opens it in a
// window of its own; closing the gallery ends the program
func Run() {
	l := newLauncher()
	ui.Run(ui.Options{Title: "vgoui — examples", Width: 1100, Height: 760, MinWidth: 420, MinHeight: 360,
		SystemTheme: true}, l.view)
}

// thumbKey is the key of an example's picture in the theme
func thumbKey(name string, dark bool) string {
	if dark {
		return name + "-dark"
	}
	return name
}

// shoot makes the pictures of the examples in the theme in other
// processes, a few at a time, and shows each when it is made
func (l *launcher) shoot(u *ui.Ctx, dark bool) {
	if l.shot[dark] {
		return
	}
	l.shot[dark] = true
	exe, err := os.Executable()
	if err != nil {
		return
	}
	dir, err := os.MkdirTemp("", "vgoui-thumbs")
	if err != nil {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	go func() { <-u.Done(); cancel() }()
	go func() {
		defer os.RemoveAll(dir)
		sem := make(chan struct{}, 3)
		var wg sync.WaitGroup
		for i := range Apps {
			a := &Apps[i]
			wg.Add(1)
			sem <- struct{}{}
			go func() {
				defer func() { <-sem; wg.Done() }()
				file := filepath.Join(dir, a.Name+".png")
				args := []string{"-thumb", file, a.Name}
				if dark {
					args = append(args, "-dark")
				}
				if exec.CommandContext(ctx, exe, args...).Run() != nil {
					return
				}
				f, err := os.Open(file)
				if err != nil {
					return
				}
				img, err := png.Decode(f)
				f.Close()
				if err != nil {
					return
				}
				th := ui.ScaleImage(img, 480, 300, true)
				ui.Post(func() {
					l.thumbs[thumbKey(a.Name, dark)] = th
					u.Wake()
				})
			}()
		}
		wg.Wait()
	}()
}

// picture is the card's picture: the example's, or a drawing of its section
func (l *launcher) picture(a *App) image.Image {
	if img := l.thumbs[thumbKey(a.Name, l.dark)]; img != nil {
		return img
	}
	if img := l.thumbs[thumbKey(a.Name, !l.dark)]; img != nil { // the other theme's, while this one's is made
		return img
	}
	if img := l.drawn[a.Name]; img != nil {
		return img
	}
	sc := sections[sectionOf[a.Name]]
	icon, ok := iconOf[a.Name]
	if !ok {
		icon = sc.icon
	}
	img := ui.DrawImage(480, 300, 1, func(p *ui.Painter) {
		light := mix(sc.color, color.NRGBA{255, 255, 255, 255}, 0.55)
		p.Gradient(0, 0, 480, 300, light, mix(sc.color, color.NRGBA{255, 255, 255, 255}, 0.2), true)
		p.Icon(icon, 200, 110, 80, color.NRGBA{255, 255, 255, 220})
	})
	l.drawn[a.Name] = img
	return img
}

func mix(a, b color.NRGBA, k float64) color.NRGBA {
	m := func(x, y uint8) uint8 { return uint8(float64(x) + (float64(y)-float64(x))*k + 0.5) }
	return color.NRGBA{m(a.R, b.R), m(a.G, b.G), m(a.B, b.B), 255}
}

// shown are the examples of the section that match the search
func (l *launcher) shown() []*App {
	q := strings.ToLower(strings.TrimSpace(l.query))
	var out []*App
	for i := range Apps {
		a := &Apps[i]
		if l.section > 0 && sectionOf[a.Name] != l.section-1 {
			continue
		}
		if q != "" && !strings.Contains(strings.ToLower(a.Title+" "+a.Name+" "+a.Description), q) {
			continue
		}
		out = append(out, a)
	}
	slices.SortStableFunc(out, func(x, y *App) int { return rank[x.Name] - rank[y.Name] })
	return out
}

func (l *launcher) view(u *ui.Ctx) {
	if !l.started {
		l.started = true
		l.dark = ui.SystemDark()
	}
	if Thumbnails {
		l.shoot(u, l.dark) // once for each theme
	}
	th := u.Theme()
	u.WindowPadding(0)
	if u.Shortcut(ui.KeyF, ui.Mods{Ctrl: true}) || u.Shortcut(ui.KeyK, ui.Mods{Ctrl: true}) {
		l.focus = -2 // the search
	}
	// the head
	u.Look(ui.WidgetStyle{Fill: th.Field, Radius: -1}).Padding(18).Spacing(12).Col(func() {
		u.Spacing(12).Row(func() {
			u.Spacing(2).Weight(1).Col(func() {
				u.FontSize(th.FontSize * 1.7).Style(ui.Bold).Label("vgoui")
				u.Color(th.DimText).Text("A desktop UI in pure Go: each example opens in a window of its own")
			})
			icon := ui.IconMoon
			if l.dark {
				icon = ui.IconSun
			}
			if u.Align(ui.AlignStart).IconButton(icon, "Light or dark") {
				l.dark = !l.dark
				if l.dark {
					u.SetTheme(ui.DarkTheme())
				} else {
					u.SetTheme(ui.LightTheme())
				}
			}
		})
		u.Spacing(10).Wrap(func() {
			names := []string{"All"}
			for _, s := range sections {
				names = append(names, s.name)
			}
			u.Segments("sections", &l.section, names)
			u.Size(260, 0).Placeholder("Search (Ctrl+F)").TextBox("search", &l.query)
			if l.focus == -2 {
				u.Focus()
				l.focus = -1
			}
		})
	})
	u.Separator()
	list := l.shown()
	u.Padding(18).Scroll("cards", func() {
		if len(list) == 0 {
			u.Space(40)
			u.Align(ui.AlignCenter).Color(th.DimText).Label("No example matches")
			return
		}
		w, _ := u.WindowSize()
		gap := 16
		cols := max(1, min(5, (w-36+gap)/(240+gap)))
		cardW := (w - 36 - th.ScrollBarSize - (cols-1)*gap) / cols
		for si, sc := range sections {
			var in []*App
			for _, a := range list {
				if sectionOf[a.Name] == si {
					in = append(in, a)
				}
			}
			if len(in) == 0 {
				continue
			}
			u.ID(si, func() {
				u.Space(4)
				u.Spacing(8).Row(func() {
					u.Color(sc.color).Size(18, 18).IconLabel(sc.icon)
					u.FontSize(th.FontSize * 1.2).Style(ui.Bold).Label(sc.name)
					u.Color(th.DimText).Labelf("%d", len(in))
				})
				u.Space(2)
				u.Spacing(gap).Grid(cols, nil, func() {
					for _, a := range in {
						l.card(u, a, cardW)
					}
					for k := len(in); k%cols != 0; k++ { // the last row keeps its widths
						u.Size(cardW, 0).Col(func() {})
					}
				})
				u.Space(14)
			})
		}
	})
	u.Separator()
	u.Padding(8).Row(func() {
		u.Space(10)
		u.Color(th.DimText).Labelf("%d of %d examples", len(list), len(Apps))
		u.Spacer()
		u.Color(th.DimText).Style(ui.Mono).Label("go run . <name>")
		u.Space(10)
	})
}

// card shows an example: its picture, its title, what it shows; a click,
// Enter or a double click opens it
func (l *launcher) card(u *ui.Ctx, a *App, w int) {
	th := u.Theme()
	s := sections[sectionOf[a.Name]]
	look := ui.WidgetStyle{Fill: th.Field, FillHover: mix(th.Field, th.Accent, 0.06), Border: th.Border, Radius: 12}
	pw := w - 2*10
	u.PushIDString(a.Name)
	defer u.PopID()
	u.Size(w, 0).Look(look).Padding(10).Spacing(8).Col(func() {
		u.Look(ui.WidgetStyle{Radius: 8}).Size(pw, pw*10/16).Image(l.picture(a))
		u.Spacing(8).Row(func() {
			u.Look(ui.WidgetStyle{Fill: mix(th.Field, s.color, 0.16), Radius: 6}).Padding(4).Col(func() {
				u.Color(s.color).Size(16, 16).IconLabel(s.icon)
			})
			u.Weight(1).FontSize(th.FontSize * 1.15).Style(ui.Bold).Label(a.Title)
			u.Look(ui.WidgetStyle{Fill: mix(th.Field, th.Text, 0.06), Radius: 6}).Padding(3).Row(func() {
				u.Space(3)
				u.Color(th.DimText).Style(ui.Mono).FontSize(th.FontSize * 0.85).Label(a.Name)
				u.Space(3)
			})
		})
		u.Color(th.DimText).Text(a.Description)
	})
	u.Focusable()
	u.Tooltip("Open " + a.Title)
	if u.Clicked() || u.Focused() && (u.Shortcut(ui.KeyEnter, ui.Mods{}) || u.Shortcut(ui.KeySpace, ui.Mods{})) {
		l.open(a)
	}
}
