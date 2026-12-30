package logs

import (
	"bufio"
	"fmt"
	"io"
	"math/rand/v2"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/randstev/vgoui/ui"
)

type level uint8

const (
	lTrace level = iota
	lDebug
	lInfo
	lWarn
	lError
	lFatal
	nLevels
)

var levelNames = [nLevels]string{"TRACE", "DEBUG", "INFO", "WARN", "ERROR", "FATAL"}

// entry is one line of the log, with the lines that go with it (a stack
// trace). Entries do not change once added: a search reads them in a
// goroutine while more are added.
type entry struct {
	seq  uint64 // its number: the key of its row
	at   int64  // unix nanoseconds
	lvl  level
	src  uint16
	text string   // with the escapes of a terminal
	more []string // the lines after it
}

// plain is the text searched: without the escapes, with the lines after it
func (e *entry) plain() string {
	s := ui.StripANSI(e.text)
	if len(e.more) == 0 {
		return s
	}
	return s + "\n" + ui.StripANSI(strings.Join(e.more, "\n"))
}

// bucket counts the lines of one second
type bucket struct {
	sec          int64
	n, warn, err int32
}

// store keeps the last lines: as many as keep, the oldest go
type store struct {
	lines   []entry
	next    uint64 // the number of the next line
	keep    int
	sources []string
	srcIdx  map[string]uint16
	buckets []bucket
	version int // changes with the lines
}

func newStore(keep int) *store {
	return &store{keep: keep, next: 1, srcIdx: map[string]uint16{}}
}

func (s *store) source(name string) uint16 {
	if k, ok := s.srcIdx[name]; ok {
		return k
	}
	k := uint16(len(s.sources))
	s.sources = append(s.sources, name)
	s.srcIdx[name] = k
	return k
}

// base is the number of the first line kept
func (s *store) base() uint64 {
	if len(s.lines) == 0 {
		return s.next
	}
	return s.lines[0].seq
}

// get is the line of the number, nil if it is gone
func (s *store) get(seq uint64) *entry {
	b := s.base()
	if seq < b || seq-b >= uint64(len(s.lines)) {
		return nil
	}
	return &s.lines[seq-b]
}

// add numbers the lines and keeps them; it returns the first new number
func (s *store) add(batch []entry) uint64 {
	first := s.next
	for i := range batch {
		e := &batch[i]
		e.seq = s.next
		s.next++
		sec := e.at / 1e9
		if n := len(s.buckets); n == 0 || s.buckets[n-1].sec != sec {
			s.buckets = append(s.buckets, bucket{sec: sec})
		}
		b := &s.buckets[len(s.buckets)-1]
		b.n++
		switch {
		case e.lvl >= lError:
			b.err++
		case e.lvl == lWarn:
			b.warn++
		}
	}
	s.lines = append(s.lines, batch...)
	s.trim()
	s.version++
	return first
}

// trim lets the oldest lines go, a part at a time: the lines move to a new
// array then, and a search in a goroutine keeps reading the old one
func (s *store) trim() {
	if len(s.lines) <= s.keep+max(s.keep/16, 1024) {
		return
	}
	drop := len(s.lines) - s.keep
	s.lines = append(make([]entry, 0, s.keep+s.keep/8), s.lines[drop:]...)
	k := sort.Search(len(s.buckets), func(i int) bool { return s.buckets[i].sec >= s.lines[0].at/1e9 })
	s.buckets = s.buckets[k:]
}

func (s *store) clear() {
	s.lines = nil
	s.buckets = nil
	s.version++
}

// atTime is the number of the first line at t or after
func (s *store) atTime(t int64) uint64 {
	k := sort.Search(len(s.lines), func(i int) bool { return s.lines[i].at >= t })
	if k == len(s.lines) {
		return s.next - 1
	}
	return s.lines[k].seq
}

// --- What is shown -----------------------------------------------------------------------

// filter is what the lines shown must be
type filter struct {
	levels [nLevels]bool
	src    int // -1: all
	text   string
	regex  bool
	re     *regexp.Regexp
	lower  string
	bad    bool // a regex that does not compile
}

func (f *filter) prepare() {
	f.re, f.bad, f.lower = nil, false, strings.ToLower(f.text)
	if f.regex && f.text != "" {
		re, err := regexp.Compile("(?i)" + f.text)
		f.re, f.bad = re, err != nil
	}
}

// all tells whether every line passes
func (f *filter) all() bool {
	for _, on := range f.levels {
		if !on {
			return false
		}
	}
	return f.src < 0 && (f.text == "" || f.bad)
}

func (f *filter) match(e *entry) bool {
	if !f.levels[e.lvl] || f.src >= 0 && int(e.src) != f.src {
		return false
	}
	return f.text == "" || f.bad || matchText(e, f.lower, f.re)
}

// matchText tells whether the text of the line has q (lower case) or re
func matchText(e *entry, lower string, re *regexp.Regexp) bool {
	if re != nil {
		return re.MatchString(e.plain())
	}
	return containsFold(e.plain(), lower)
}

// containsFold is strings.Contains without regard to case; q in lower case
func containsFold(s, q string) bool {
	if q == "" {
		return true
	}
	for i := 0; i+len(q) <= len(s); i++ {
		if lowerByte(s[i]) != q[0] {
			continue
		}
		j := 1
		for j < len(q) && lowerByte(s[i+j]) == q[j] {
			j++
		}
		if j == len(q) {
			return true
		}
	}
	return strings.Contains(strings.ToLower(s), q) // letters beyond ASCII
}

func lowerByte(b byte) byte {
	if b >= 'A' && b <= 'Z' {
		return b + 32
	}
	return b
}

// spans are the places of q (lower case) or re in s, for the highlights
func spans(s, lower string, re *regexp.Regexp) [][]int {
	if re != nil {
		return re.FindAllStringIndex(s, 50)
	}
	if lower == "" {
		return nil
	}
	ls := strings.ToLower(s)
	if len(ls) != len(s) {
		return nil
	}
	var out [][]int
	for from := 0; len(out) < 50; {
		k := strings.Index(ls[from:], lower)
		if k < 0 {
			break
		}
		out = append(out, []int{from + k, from + k + len(lower)})
		from += k + len(lower)
	}
	return out
}

// --- Lines made up -----------------------------------------------------------------------

// gen makes up the lines of a busy service
type gen struct {
	r     *rand.Rand
	srcs  []string
	paths []string
	users []string
	// lines left of an incident: errors, a burst
	incident int
}

func newGen(seed uint64) *gen {
	return &gen{
		r:     rand.New(rand.NewPCG(seed, 7)),
		srcs:  []string{"api", "db", "auth", "worker", "cache", "web"},
		paths: []string{"/api/users", "/api/orders", "/api/orders/42", "/login", "/static/app.js", "/api/search", "/health"},
		users: []string{"ann", "boris", "clara", "dmitri", "eva", "farid"},
	}
}

const (
	esc   = "\x1b["
	reset = esc + "0m"
)

// make makes n lines from the time at, dt apart
func (g *gen) make(n int, at time.Time, dt time.Duration) []entry {
	out := make([]entry, 0, n)
	t := float64(at.UnixNano())
	for range n {
		out = append(out, g.one(int64(t)))
		// unevenly: busy minutes, and incidents with errors, faster
		step := float64(dt) * (0.4 + 1.2*g.r.Float64())
		if g.incident > 0 {
			step /= 3
		}
		t += step
	}
	return out
}

func (g *gen) one(t int64) entry {
	r := g.r
	// the sources of the store start with the generator's (newApp)
	e := entry{at: t, src: uint16(r.IntN(len(g.srcs))), lvl: lInfo}
	p := r.IntN(1000)
	if g.incident > 0 {
		g.incident--
		if r.IntN(2) == 0 {
			p = r.IntN(60) // an error or a warning
		}
	} else if r.IntN(20000) == 0 {
		g.incident = 1000 + r.IntN(3000)
	}
	switch {
	case p < 3:
		e.lvl = lError
		e.text = fmt.Sprintf("panic: runtime error: index out of range [%d] with length %d", r.IntN(9)+1, r.IntN(1))
		e.more = []string{
			"",
			"goroutine " + fmt.Sprint(r.IntN(900)+1) + " [running]:",
			"main.(*server).handle(0xc000132000, {0x7f2c, 0xc0001a0000})",
			"\t/src/service/server.go:" + fmt.Sprint(r.IntN(400)+20) + " +0x1d4",
			"net/http.HandlerFunc.ServeHTTP(...)",
			"\t/usr/local/go/src/net/http/server.go:2166",
			"net/http.(*conn).serve(0xc0000b4000, {0x8a1e40, 0xc0000a6000})",
			"\t/usr/local/go/src/net/http/server.go:2009 +0x8ed",
		}
	case p < 15:
		e.lvl = lError
		e.text = fmt.Sprintf("%s query failed after %dms: %sconnection reset by peer%s (attempt %d of 3)",
			[]string{"SELECT", "UPDATE", "INSERT"}[r.IntN(3)], r.IntN(900)+100, esc+"1m", reset, r.IntN(3)+1)
	case p < 60:
		e.lvl = lWarn
		e.text = fmt.Sprintf("slow request %s took %s%dms%s (limit 250ms)", g.paths[r.IntN(len(g.paths))],
			esc+"33m", r.IntN(2000)+250, reset)
	case p < 300:
		e.lvl = lDebug
		e.text = fmt.Sprintf("cache %s key=user:%d ttl=%ds", []string{"hit", "miss", "set"}[r.IntN(3)], r.IntN(100000), r.IntN(600))
	case p < 340:
		e.lvl = lTrace
		e.text = fmt.Sprintf("span %016x parent=%08x %s", r.Uint64(), r.Uint32(), []string{"start", "end"}[r.IntN(2)])
	case p < 360:
		e.text = fmt.Sprintf("user %s%s%s signed in from 10.0.%d.%d", esc+"1;36m", g.users[r.IntN(len(g.users))], reset, r.IntN(255), r.IntN(255))
	case p < 361:
		e.lvl = lFatal
		e.text = "out of memory: cannot allocate " + fmt.Sprint(r.IntN(900)+100) + " MB"
	default:
		code := []int{200, 200, 200, 200, 201, 204, 304, 404, 500}[r.IntN(9)]
		col := "32m"
		switch {
		case code >= 500:
			col = "31m"
		case code >= 400:
			col = "33m"
		case code >= 300:
			col = "36m"
		}
		method := []string{"GET", "GET", "GET", "POST", "PUT", "DELETE"}[r.IntN(6)]
		e.text = fmt.Sprintf("%s%-6s%s %s %s%d%s %s%dms%s %dB", esc+"1m", method, reset, g.paths[r.IntN(len(g.paths))],
			esc+col, code, reset, esc+"2m", r.IntN(120)+1, reset, r.IntN(90000)+100)
	}
	return e
}

// --- Files -----------------------------------------------------------------------------

var (
	reTime  = regexp.MustCompile(`^\[?(\d{4}-\d\d-\d\d[T ]\d\d:\d\d:\d\d(?:[.,]\d+)?(?:Z|[+-]\d\d:?\d\d)?)\]?\s*`)
	reLevel = regexp.MustCompile(`^\[?(TRACE|DEBUG|INFO|NOTICE|WARN|WARNING|ERROR|ERR|FATAL|CRITICAL|PANIC)\]?:?\s*`)
	reSrc   = regexp.MustCompile(`^\[([\w.\-/]{1,24})\]:?\s*`)
)

var levelWords = map[string]level{"TRACE": lTrace, "DEBUG": lDebug, "INFO": lInfo, "NOTICE": lInfo, "WARN": lWarn,
	"WARNING": lWarn, "ERROR": lError, "ERR": lError, "FATAL": lFatal, "CRITICAL": lFatal, "PANIC": lFatal}

var timeLayouts = []string{time.RFC3339Nano, "2006-01-02T15:04:05.999999999", "2006-01-02 15:04:05.999999999",
	"2006-01-02 15:04:05,999", "2006-01-02T15:04:05.999999999-0700"}

// parser cuts the lines of a file into entries: a time, a level and a
// source at the start when they are there; a line that does not start with
// a time goes with the entry before it when entries have times
type parser struct {
	names []string // of the sources: the src of the entries made
	idx   map[string]uint16
	last  int64
	timed bool
}

func (p *parser) source(name string) uint16 {
	if p.idx == nil {
		p.idx = map[string]uint16{}
	}
	if k, ok := p.idx[name]; ok {
		return k
	}
	p.idx[name] = uint16(len(p.names))
	p.names = append(p.names, name)
	return p.idx[name]
}

func (p *parser) line(out []entry, l string) []entry {
	l = strings.TrimRight(l, "\r")
	rest := l
	at := int64(0)
	if m := reTime.FindStringSubmatch(rest); m != nil {
		for _, lay := range timeLayouts {
			if t, err := time.ParseInLocation(lay, strings.Replace(m[1], ",", ".", 1), time.Local); err == nil {
				at = t.UnixNano()
				break
			}
		}
		if at != 0 {
			rest = rest[len(m[0]):]
			p.timed = true
		}
	}
	if at == 0 && p.timed && len(out) > 0 { // the lines of a stack trace
		e := &out[len(out)-1]
		e.more = append(e.more, l)
		return out
	}
	if at == 0 {
		at = p.last
	}
	p.last = at
	e := entry{at: at, lvl: lInfo}
	if m := reLevel.FindStringSubmatch(rest); m != nil {
		e.lvl = levelWords[m[1]]
		rest = rest[len(m[0]):]
	}
	src := "file"
	if m := reSrc.FindStringSubmatch(rest); m != nil {
		src = m[1]
		rest = rest[len(m[0]):]
	}
	e.src = p.source(src)
	e.text = rest
	return append(out, e)
}

// readLines reads r in batches of entries, given to batch with the names
// of their sources and the share of the file read; it stops when stop is
// closed
func readLines(r io.Reader, size int64, stop <-chan struct{}, batch func([]entry, []string, float64)) error {
	p := &parser{}
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 1<<20), 1<<24)
	var out []entry
	var read int64
	for sc.Scan() {
		read += int64(len(sc.Bytes())) + 1
		out = p.line(out, sc.Text())
		if len(out) >= 20000 {
			// the last entry may get more lines: it goes with the next batch
			keep := out[len(out)-1]
			select {
			case <-stop:
				return nil
			default:
			}
			batch(out[:len(out)-1], slices.Clone(p.names), float64(read)/float64(max(size, 1)))
			out = []entry{keep}
		}
	}
	batch(out, p.names, 1)
	return sc.Err()
}
