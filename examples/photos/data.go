package photos

import (
	"fmt"
	"image/color"
	"math/rand/v2"
	"slices"
	"strings"
	"time"
)

// place is where photos were taken
type place struct {
	name     string
	lat, lon float64
}

var places = []place{
	{"Lisbon", 38.72, -9.14}, {"Porto", 41.15, -8.61}, {"Madrid", 40.42, -3.70}, {"Paris", 48.86, 2.35},
	{"Reykjavik", 64.15, -21.94}, {"Oslo", 59.91, 10.75}, {"Rome", 41.90, 12.50}, {"Vienna", 48.21, 16.37},
	{"Prague", 50.08, 14.44}, {"Kyoto", 35.01, 135.77}, {"Cape Town", -33.92, 18.42}, {"Vancouver", 49.28, -123.12},
	{"Edinburgh", 55.95, -3.19}, {"Home", 52.37, 4.90},
}

var cameras = []struct{ name, lens string }{
	{"Fujifilm X-T5", "XF 16-55mm F2.8"}, {"Sony A7 IV", "FE 24-70mm F2.8 GM"},
	{"iPhone 15 Pro", "Main camera 6.86mm"}, {"Ricoh GR III", "GR 18.3mm F2.8"},
}

// labelColors are the colour labels a photo may have, 0 none
var labelColors = []color.NRGBA{{}, {0xE5, 0x48, 0x4D, 255}, {0xF5, 0xA6, 0x23, 255}, {0xF2, 0xD1, 0x3C, 255},
	{0x46, 0xA7, 0x58, 255}, {0x3E, 0x7B, 0xFA, 255}, {0x8E, 0x4E, 0xC6, 255}}

var labelNames = []string{"None", "Red", "Orange", "Yellow", "Green", "Blue", "Purple"}

// edits are the changes of a photo; the zero value changes nothing
type edits struct {
	exposure    float64 // stops, -2..2
	contrast    float64 // -1..1
	saturation  float64 // -1..1
	temperature float64 // -1 (cool) .. 1 (warm)
	rotate      float64 // degrees, -45..45, after the quarter turns
	quarter     int     // quarter turns clockwise
	crop        [4]float64
	cropped     bool // crop is the part kept: x0, y0, x1, y1 of 0..1
}

func (e edits) zero() bool { return e == edits{} }

type photo struct {
	id       int
	name     string
	taken    time.Time
	place    int
	camera   int
	portrait bool
	iso      int
	aperture float64
	shutter  string
	focal    int
	seed     uint64
	scene    int
	tint     color.NRGBA // the colour shown while the picture loads
	rating   int
	label    int
	fav      bool
	keywords []string
	edit     edits
	ver      int // counts the edits: the thumbnails follow
}

// size is the photo's size in pixels, as a camera made it
func (p *photo) size() (w, h int) {
	if p.portrait {
		return 4000, 6000
	}
	return 6000, 4000
}

type album struct {
	name string
	ids  []int
}

type library struct {
	photos []*photo // newest first
	albums []*album
	now    time.Time
}

var sceneWords = [][]string{
	{"mountains", "landscape", "dusk"}, {"lake", "water", "calm"}, {"city", "night", "architecture"},
	{"forest", "trees", "green"}, {"beach", "sea", "summer"},
}

// newLibrary makes n photos, the last taken before now
func newLibrary(n int, now time.Time) *library {
	r := rand.New(rand.NewPCG(7, 11))
	lib := &library{now: now}
	day := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	pl := len(places) - 1
	for len(lib.photos) < n {
		// a day out: some photos at one place; most days none
		if r.IntN(3) == 0 {
			if r.IntN(5) == 0 {
				pl = r.IntN(len(places))
			}
			k := 1 + r.IntN(40)
			if r.IntN(6) == 0 {
				k += 40 + r.IntN(80)
			}
			at := day.Add(time.Duration(8+r.IntN(4)) * time.Hour)
			for j := 0; j < k && len(lib.photos) < n; j++ {
				at = at.Add(time.Duration(1+r.IntN(20)) * time.Minute)
				lib.photos = append(lib.photos, newPhoto(r, len(lib.photos), at, pl))
			}
		}
		day = day.AddDate(0, 0, -1)
	}
	// newest first, numbered in the order taken
	slices.SortStableFunc(lib.photos, func(a, b *photo) int { return b.taken.Compare(a.taken) })
	for k, p := range lib.photos {
		p.id = k
		p.name = fmt.Sprintf("DSCF%04d.RAF", (len(lib.photos)-k)%10000)
	}
	pick := func(name string, every int) {
		a := &album{name: name}
		for k := 0; k < len(lib.photos); k += every + r.IntN(every) {
			a.ids = append(a.ids, k)
		}
		lib.albums = append(lib.albums, a)
	}
	pick("Portfolio", 60)
	pick("Family", 25)
	pick("Prints", 200)
	lib.albums = append(lib.albums, &album{name: "To sort"})
	return lib
}

func newPhoto(r *rand.Rand, id int, at time.Time, pl int) *photo {
	p := &photo{id: id, taken: at, place: pl, camera: r.IntN(len(cameras)), seed: r.Uint64(),
		scene: r.IntN(len(sceneWords)), portrait: r.IntN(5) == 0}
	p.iso = []int{100, 160, 200, 400, 800, 1600, 3200}[r.IntN(7)]
	p.aperture = []float64{1.8, 2, 2.8, 4, 5.6, 8, 11}[r.IntN(7)]
	p.shutter = []string{"1/4000", "1/1000", "1/500", "1/250", "1/125", "1/60", "1/15", "1/2"}[r.IntN(8)]
	p.focal = []int{16, 23, 24, 35, 50, 55, 70}[r.IntN(7)]
	if r.IntN(12) == 0 {
		p.fav = true
	}
	if r.IntN(4) == 0 {
		p.rating = 1 + r.IntN(5)
	}
	if r.IntN(15) == 0 {
		p.label = 1 + r.IntN(len(labelColors)-1)
	}
	p.keywords = append(p.keywords, sceneWords[p.scene][:1+r.IntN(3)]...)
	if r.IntN(4) == 0 {
		p.keywords = append(p.keywords, "travel")
	}
	p.tint = sceneOf(p).sky[1]
	return p
}

// source is what the grid shows: the library, an album, a place, a year
type source struct {
	kind int // srcAll, srcFav, srcRecent, srcAlbum, srcPlace, srcYear
	n    int
}

const (
	srcAll = iota
	srcFav
	srcRecent
	srcAlbum
	srcPlace
	srcYear
)

// matches tells whether the photo is in the source and matches the words
func (lib *library) matches(p *photo, s source, inAlbum map[int]bool, words []string) bool {
	switch s.kind {
	case srcFav:
		if !p.fav {
			return false
		}
	case srcRecent:
		if lib.now.Sub(p.taken) > 30*24*time.Hour {
			return false
		}
	case srcAlbum:
		if !inAlbum[p.id] {
			return false
		}
	case srcPlace:
		if p.place != s.n {
			return false
		}
	case srcYear:
		if p.taken.Year() != s.n {
			return false
		}
	}
	for _, w := range words {
		if !p.has(w) {
			return false
		}
	}
	return true
}

// has tells whether a word is in the photo's keywords, place, camera or name
func (p *photo) has(w string) bool {
	for _, k := range p.keywords {
		if strings.HasPrefix(k, w) {
			return true
		}
	}
	return strings.Contains(strings.ToLower(places[p.place].name), w) ||
		strings.Contains(strings.ToLower(cameras[p.camera].name), w) ||
		strings.Contains(strings.ToLower(p.name), w)
}

// years are the years of the photos, newest first
func (lib *library) years() []int {
	var ys []int
	for _, p := range lib.photos {
		if y := p.taken.Year(); len(ys) == 0 || ys[len(ys)-1] != y {
			ys = append(ys, y)
		}
	}
	return ys
}
