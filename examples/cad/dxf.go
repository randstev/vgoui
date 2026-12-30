package cad

import (
	"bufio"
	"fmt"
	"image/color"
	"io"
	"math"
	"strconv"
	"strings"
)

// The drawings are kept as DXF, the plain text other CAD programs read: a
// list of pairs, a code and a value, a line each. Lines, polylines,
// circles, arcs, texts and the layers are read and written; a dimension
// goes out as its lines and its text.

func (m *model) writeDXF(w io.Writer) error {
	b := bufio.NewWriter(w)
	out := func(pairs ...any) {
		for k := 0; k+1 < len(pairs); k += 2 {
			switch v := pairs[k+1].(type) {
			case float64:
				fmt.Fprintf(b, "%3d\n%s\n", pairs[k], strconv.FormatFloat(v, 'f', -1, 64))
			default:
				fmt.Fprintf(b, "%3d\n%v\n", pairs[k], v)
			}
		}
	}
	out(0, "SECTION", 2, "HEADER", 9, "$ACADVER", 1, "AC1009", 0, "ENDSEC")
	out(0, "SECTION", 2, "TABLES", 0, "TABLE", 2, "LAYER", 70, len(m.layers))
	for _, l := range m.layers {
		n := aci(l.col)
		if l.hidden {
			n = -n
		}
		out(0, "LAYER", 2, l.name, 70, 0, 62, n, 6, "CONTINUOUS")
		out(999, fmt.Sprintf("color %02X%02X%02X", l.col.R, l.col.G, l.col.B))
	}
	out(0, "ENDTAB", 0, "ENDSEC", 0, "SECTION", 2, "ENTITIES")
	deg := func(a float64) float64 { return norm(a) * 180 / math.Pi }
	for i := range m.ents {
		e := &m.ents[i]
		ln := m.layers[e.layer].name
		switch e.kind {
		case line:
			out(0, "LINE", 8, ln, 10, e.p[0].x, 20, e.p[0].y, 11, e.p[1].x, 21, e.p[1].y)
		case poly:
			closed := 0
			if e.closed {
				closed = 1
			}
			out(0, "POLYLINE", 8, ln, 66, 1, 70, closed)
			for _, p := range e.p {
				out(0, "VERTEX", 8, ln, 10, p.x, 20, p.y)
			}
			out(0, "SEQEND", 8, ln)
		case circle:
			out(0, "CIRCLE", 8, ln, 10, e.p[0].x, 20, e.p[0].y, 40, e.r)
		case arc:
			out(0, "ARC", 8, ln, 10, e.p[0].x, 20, e.p[0].y, 40, e.r, 50, deg(e.a0), 51, deg(e.a1))
		case text:
			out(0, "TEXT", 8, ln, 10, e.p[0].x, 20, e.p[0].y, 40, e.r, 1, oneLine(e.s))
		case dim:
			for _, s := range e.segments() {
				out(0, "LINE", 8, ln, 10, s[0].x, 20, s[0].y, 11, s[1].x, 21, s[1].y)
			}
			a, c := e.dimLine()
			mid := a.add(c).mul(0.5)
			out(0, "TEXT", 8, ln, 10, mid.x, 20, mid.y, 40, 3.5, 1, dimText(e))
		}
	}
	out(0, "ENDSEC", 0, "EOF")
	return b.Flush()
}

func oneLine(s string) string { return strings.NewReplacer("\n", " ", "\r", "").Replace(s) }

func dimText(e *entity) string {
	return strconv.FormatFloat(math.Round(e.p[0].dist(e.p[1])*100)/100, 'f', -1, 64)
}

func readDXF(r io.Reader) (*model, error) {
	sc := bufio.NewScanner(r)
	sc.Buffer(nil, 1<<20)
	m := newModel()
	m.layers = nil
	byName := map[string]int{}
	layerOf := func(name string) int {
		if i, ok := byName[name]; ok {
			return i
		}
		byName[name] = len(m.layers)
		m.layers = append(m.layers, layer{name: name, col: color.NRGBA{0xE8, 0xE8, 0xE8, 255}})
		return len(m.layers) - 1
	}
	section, typ := "", ""
	var f map[int]string
	var xs, ys []float64 // of a light polyline
	var pl *entity
	num := func(code int) float64 {
		v, _ := strconv.ParseFloat(f[code], 64)
		if math.IsInf(v, 0) || math.IsNaN(v) {
			return 0
		}
		return math.Max(-limit, math.Min(limit, v))
	}
	add := func(e entity) {
		e.layer = layerOf(f[8])
		m.ents = append(m.ents, e)
	}
	flush := func() {
		p0 := pt{num(10), num(20)}
		rad := num(40)
		switch {
		case section == "TABLES" && typ == "LAYER" && f[2] != "":
			l := &m.layers[layerOf(f[2])]
			n, _ := strconv.Atoi(f[62])
			l.hidden = n < 0
			l.col = ofACI(n)
			var r, g, b uint8
			if k, _ := fmt.Sscanf(f[999], "color %02X%02X%02X", &r, &g, &b); k == 3 {
				l.col = color.NRGBA{r, g, b, 255}
			}
		case section != "ENTITIES":
		case typ == "LINE":
			add(entity{kind: line, p: []pt{p0, {num(11), num(21)}}})
		case typ == "CIRCLE" && rad > 0:
			add(entity{kind: circle, p: []pt{p0}, r: rad})
		case typ == "ARC" && rad > 0:
			add(entity{kind: arc, p: []pt{p0}, r: rad, a0: num(50) * math.Pi / 180, a1: num(51) * math.Pi / 180})
		case typ == "TEXT" && rad > 0:
			add(entity{kind: text, p: []pt{p0}, r: rad, s: f[1]})
		case typ == "LWPOLYLINE":
			e := entity{kind: poly, closed: int(num(70))&1 != 0}
			for k := range min(len(xs), len(ys)) {
				e.p = append(e.p, pt{xs[k], ys[k]})
			}
			if len(e.p) > 1 {
				add(e)
			}
		case typ == "POLYLINE":
			pl = &entity{kind: poly, closed: int(num(70))&1 != 0, layer: layerOf(f[8])}
		case typ == "VERTEX" && pl != nil:
			pl.p = append(pl.p, p0)
		case typ == "SEQEND" && pl != nil:
			if len(pl.p) > 1 {
				m.ents = append(m.ents, *pl)
			}
			pl = nil
		}
	}
	pairs := 0
	for sc.Scan() {
		code, err := strconv.Atoi(strings.TrimSpace(sc.Text()))
		if err != nil || !sc.Scan() {
			if err == nil {
				err = io.ErrUnexpectedEOF
			}
			return nil, fmt.Errorf("not a DXF file: line %d: %w", 2*pairs+1, err)
		}
		pairs++
		v := strings.TrimRight(sc.Text(), "\r")
		if code == 0 {
			v = strings.TrimSpace(v)
			flush()
			typ, f = v, map[int]string{}
			xs, ys = xs[:0], ys[:0]
			continue
		}
		if typ == "SECTION" && code == 2 {
			section = strings.TrimSpace(v)
		}
		if typ == "LWPOLYLINE" && (code == 10 || code == 20) {
			x, _ := strconv.ParseFloat(strings.TrimSpace(v), 64)
			if x = math.Max(-limit, math.Min(limit, x)); math.IsNaN(x) {
				x = 0
			}
			if code == 10 {
				xs = append(xs, x)
			} else {
				ys = append(ys, x)
			}
		}
		if code != 1 && code != 2 && code != 8 && code != 999 {
			v = strings.TrimSpace(v)
		}
		if f != nil {
			f[code] = v
		}
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	if pairs == 0 {
		return nil, fmt.Errorf("not a DXF file: it is empty")
	}
	flush()
	if len(m.layers) == 0 {
		layerOf("0")
	}
	return m, nil
}

// the first colours of the index DXF has
var acis = []color.NRGBA{1: {255, 0, 0, 255}, 2: {255, 255, 0, 255}, 3: {0, 255, 0, 255}, 4: {0, 255, 255, 255},
	5: {0, 0, 255, 255}, 6: {255, 0, 255, 255}, 7: {0xE8, 0xE8, 0xE8, 255}}

func aci(c color.NRGBA) int {
	best, at := math.MaxInt, 7
	for k := 1; k < len(acis); k++ {
		a := acis[k]
		dr, dg, db := int(a.R)-int(c.R), int(a.G)-int(c.G), int(a.B)-int(c.B)
		if d := dr*dr + dg*dg + db*db; d < best {
			best, at = d, k
		}
	}
	return at
}

func ofACI(n int) color.NRGBA {
	if n < 0 {
		n = -n
	}
	if n >= 1 && n < len(acis) {
		return acis[n]
	}
	return acis[7]
}
