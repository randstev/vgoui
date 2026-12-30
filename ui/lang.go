package ui

import (
	"image/color"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Language colours code in an Editor (EditorOptions.Language). The
// library knows the common ones (LanguageFor, LanguageNamed); a program
// makes its own of the same parts. A comment or a string may go on over
// several lines: the editor keeps where each line starts.
type Language struct {
	Name       string
	Extensions []string // ".go"; or a whole name: "Makefile"

	Keywords  []string
	Types     []string // built-in types
	Constants []string // true, nil, None...
	NoCase    bool     // of SQL: the words in any case

	LineComment  []string  // "//", "#"
	BlockComment [2]string // "/*", "*/"
	Quotes       string    // the quotes of strings that end on their line: `"'`
	RawQuotes    string    // of strings without escapes that may go on over lines: "`"
	LongStrings  []string  // strings that may go on over lines: `"""`
	Calls        bool      // a name before "(" is a function
	Preprocessor bool      // a line that begins with # (C)
	Decorators   bool      // @name (Python, Java)
	Variables    bool      // $name (shell, PHP)
	Keys         bool      // a name before ":" or "=" is a key (JSON, YAML, TOML)
	Markup       bool      // <tags attr="value">
	Markdown     bool

	words map[string]uint8
}

const (
	tKeyword = iota + 1
	tType
	tConstant
)

func (l *Language) word(w string) uint8 {
	if l.words == nil {
		l.words = map[string]uint8{}
		for _, s := range l.Keywords {
			l.words[l.fold(s)] = tKeyword
		}
		for _, s := range l.Types {
			l.words[l.fold(s)] = tType
		}
		for _, s := range l.Constants {
			l.words[l.fold(s)] = tConstant
		}
	}
	return l.words[l.fold(w)]
}

func (l *Language) fold(s string) string {
	if l.NoCase {
		return strings.ToLower(s)
	}
	return s
}

// The states at the start of a line
const (
	lsNone    uint16 = iota
	lsComment        // in a block comment
	lsTag            // in a tag of markup
	lsFence          // in a block of code of Markdown
	lsRaw            // + the quote's place in RawQuotes
	lsLong    = 64   // + the place in LongStrings
)

// Highlight colours a line that starts in the state; it returns the spans
// and the state at its end
func (l *Language) highlight(line string, state uint16, sy *Syntax) ([]Span, uint16) {
	var spans []Span
	add := func(a, b int, col color.NRGBA, style FontStyle) {
		if b > a {
			if n := len(spans); n > 0 && spans[n-1].To == a && spans[n-1].Color == col && spans[n-1].Style == style {
				spans[n-1].To = b
				return
			}
			spans = append(spans, Span{From: a, To: b, Color: col, Style: style})
		}
	}
	if l.Markdown {
		return l.markdown(line, state, sy, add)
	}
	i := 0
	n := len(line)
	for i < n {
		switch {
		case state == lsComment:
			end := strings.Index(line[i:], l.BlockComment[1])
			if end < 0 {
				add(i, n, sy.Comment, Italic)
				return spans, state
			}
			add(i, i+end+len(l.BlockComment[1]), sy.Comment, Italic)
			i += end + len(l.BlockComment[1])
			state = lsNone
			continue
		case state >= lsLong && int(state-lsLong) < len(l.LongStrings):
			d := l.LongStrings[state-lsLong]
			end := strings.Index(line[i:], d)
			if end < 0 {
				add(i, n, sy.String, 0)
				return spans, state
			}
			add(i, i+end+len(d), sy.String, 0)
			i += end + len(d)
			state = lsNone
			continue
		case state >= lsRaw && state < lsLong && int(state-lsRaw) < len(l.RawQuotes):
			q := l.RawQuotes[state-lsRaw]
			end := strings.IndexByte(line[i:], q)
			if end < 0 {
				add(i, n, sy.String, 0)
				return spans, state
			}
			add(i, i+end+1, sy.String, 0)
			i += end + 1
			state = lsNone
			continue
		case state == lsTag:
			i, state = l.tag(line, i, sy, add)
			continue
		}
		c := line[i]
		rest := line[i:]
		if c == ' ' || c == '\t' {
			i++
			continue
		}
		if l.Preprocessor && c == '#' && strings.TrimSpace(line[:i]) == "" {
			add(i, n, sy.Meta, 0)
			return spans, state
		}
		if lc := l.startsLineComment(rest); lc {
			add(i, n, sy.Comment, Italic)
			return spans, state
		}
		if bc := l.BlockComment[0]; bc != "" && strings.HasPrefix(rest, bc) {
			state = lsComment
			add(i, i+len(bc), sy.Comment, Italic)
			i += len(bc)
			continue
		}
		if l.Markup && strings.HasPrefix(rest, "<!--") {
			end := strings.Index(rest[4:], "-->")
			if end < 0 {
				add(i, n, sy.Comment, Italic)
				return spans, lsNone
			}
			add(i, i+4+end+3, sy.Comment, Italic)
			i += 4 + end + 3
			continue
		}
		if l.Markup && c == '<' && i+1 < n && (isWordStart(rune(line[i+1])) || line[i+1] == '/' || line[i+1] == '!' || line[i+1] == '?') {
			i, state = l.tag(line, i, sy, add)
			continue
		}
		if l.Markup && c == '&' {
			if end := strings.IndexByte(rest, ';'); end > 0 && end < 10 {
				add(i, i+end+1, sy.Constant, 0)
				i += end + 1
				continue
			}
		}
		matched := false
		for k, d := range l.LongStrings {
			if strings.HasPrefix(rest, d) {
				end := strings.Index(line[i+len(d):], d)
				if end < 0 {
					add(i, n, sy.String, 0)
					return spans, lsLong + uint16(k)
				}
				add(i, i+len(d)+end+len(d), sy.String, 0)
				i += len(d) + end + len(d)
				matched = true
				break
			}
		}
		if matched {
			continue
		}
		if k := strings.IndexByte(l.RawQuotes, c); k >= 0 {
			end := strings.IndexByte(line[i+1:], c)
			if end < 0 {
				add(i, n, sy.String, 0)
				return spans, lsRaw + uint16(k)
			}
			add(i, i+end+2, sy.String, 0)
			i += end + 2
			continue
		}
		if strings.IndexByte(l.Quotes, c) >= 0 && !l.Markup {
			j := i + 1
			for j < n && line[j] != c {
				if line[j] == '\\' {
					j++
				}
				j++
			}
			j = min(j+1, n)
			col := sy.String
			if l.Keys && isKeyAfter(line, j) {
				col = sy.Tag
			}
			add(i, j, col, 0)
			i = j
			continue
		}
		if c >= '0' && c <= '9' || c == '.' && i+1 < n && line[i+1] >= '0' && line[i+1] <= '9' {
			j := i + 1
			for j < n {
				d := line[j]
				if d >= '0' && d <= '9' || d >= 'a' && d <= 'z' || d >= 'A' && d <= 'Z' || d == '_' || d == '.' ||
					(d == '+' || d == '-') && (line[j-1] == 'e' || line[j-1] == 'E') && !strings.HasPrefix(line[i:], "0x") {
					j++
					continue
				}
				break
			}
			add(i, j, sy.Number, 0)
			i = j
			continue
		}
		if l.Decorators && c == '@' || l.Variables && c == '$' {
			j := i + 1
			if j < n && line[j] == '{' {
				if end := strings.IndexByte(line[j:], '}'); end > 0 {
					add(i, j+end+1, sy.Constant, 0)
					i = j + end + 1
					continue
				}
			}
			for j < n && isWordByte(line, j) {
				_, sz := utf8.DecodeRuneInString(line[j:])
				j += sz
			}
			col := sy.Meta
			if c == '$' {
				col = sy.Constant
			}
			add(i, j, col, 0)
			i = j
			continue
		}
		if r, sz := utf8.DecodeRuneInString(rest); isWordStart(r) {
			j := i + sz
			for j < n && isWordByte(line, j) {
				_, s := utf8.DecodeRuneInString(line[j:])
				j += s
			}
			w := line[i:j]
			switch {
			case l.Keys && isKeyAfter(line, j) && !l.Calls:
				add(i, j, sy.Tag, 0)
			case l.word(w) == tKeyword:
				add(i, j, sy.Keyword, 0)
			case l.word(w) == tType:
				add(i, j, sy.Type, 0)
			case l.word(w) == tConstant:
				add(i, j, sy.Constant, 0)
			case l.Calls && nextNonSpace(line, j) == '(':
				add(i, j, sy.Func, 0)
			}
			i = j
			continue
		}
		if strings.IndexByte("+-*/%=<>!&|^~?:;,.()[]{}", c) >= 0 {
			add(i, i+1, sy.Operator, 0)
			i++
			continue
		}
		_, sz := utf8.DecodeRuneInString(rest)
		i += sz
	}
	return spans, state
}

func (l *Language) startsLineComment(s string) bool {
	for _, p := range l.LineComment {
		if p != "" && strings.HasPrefix(s, p) {
			return true
		}
	}
	return false
}

// tag colours markup from a "<" (or inside a tag) to its ">"
func (l *Language) tag(line string, i int, sy *Syntax, add func(a, b int, col color.NRGBA, style FontStyle)) (int, uint16) {
	n := len(line)
	if i < n && line[i] == '<' {
		j := i + 1
		for j < n && (line[j] == '/' || line[j] == '!' || line[j] == '?') {
			j++
		}
		add(i, j, sy.Operator, 0)
		k := j
		for k < n && (isWordByte(line, k) || line[k] == ':' || line[k] == '-') {
			_, sz := utf8.DecodeRuneInString(line[k:])
			k += sz
		}
		add(j, k, sy.Tag, 0)
		i = k
	}
	for i < n {
		c := line[i]
		switch {
		case c == '>' || c == '/' && i+1 < n && line[i+1] == '>' || c == '?' && i+1 < n && line[i+1] == '>':
			e := i + 1
			if c != '>' {
				e = i + 2
			}
			add(i, e, sy.Operator, 0)
			return e, lsNone
		case c == '"' || c == '\'':
			end := strings.IndexByte(line[i+1:], c)
			if end < 0 {
				add(i, n, sy.String, 0)
				return n, lsTag
			}
			add(i, i+end+2, sy.String, 0)
			i += end + 2
		case isWordByte(line, i):
			j := i
			for j < n && (isWordByte(line, j) || line[j] == '-' || line[j] == ':') {
				_, sz := utf8.DecodeRuneInString(line[j:])
				j += sz
			}
			add(i, j, sy.Type, 0)
			i = j
		default:
			i++
		}
	}
	return n, lsTag
}

func (l *Language) markdown(line string, state uint16, sy *Syntax, add func(a, b int, col color.NRGBA, style FontStyle)) ([]Span, uint16) {
	var spans []Span
	collect := func(a, b int, col color.NRGBA, style FontStyle) {
		if b > a {
			spans = append(spans, Span{From: a, To: b, Color: col, Style: style})
		}
	}
	_ = add
	t := strings.TrimSpace(line)
	if strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~") {
		collect(0, len(line), sy.Meta, 0)
		if state == lsFence {
			return spans, lsNone
		}
		return spans, lsFence
	}
	if state == lsFence {
		collect(0, len(line), sy.String, 0)
		return spans, state
	}
	switch {
	case strings.HasPrefix(t, "#"):
		collect(0, len(line), sy.Keyword, Bold)
		return spans, state
	case strings.HasPrefix(t, ">"):
		collect(0, len(line), sy.Comment, Italic)
		return spans, state
	case strings.HasPrefix(t, "- ") || strings.HasPrefix(t, "* ") || strings.HasPrefix(t, "+ "):
		k := strings.Index(line, t[:1])
		collect(k, k+1, sy.Operator, Bold)
	}
	i, n := 0, len(line)
	for i < n {
		switch c := line[i]; {
		case c == '`':
			end := strings.IndexByte(line[i+1:], '`')
			if end < 0 {
				i++
				continue
			}
			collect(i, i+end+2, sy.String, 0)
			i += end + 2
		case strings.HasPrefix(line[i:], "**") || strings.HasPrefix(line[i:], "__"):
			end := strings.Index(line[i+2:], line[i:i+2])
			if end < 0 {
				i += 2
				continue
			}
			collect(i, i+end+4, color.NRGBA{}, Bold)
			i += end + 4
		case (c == '*' || c == '_') && i+1 < n && line[i+1] != ' ':
			end := strings.IndexByte(line[i+1:], c)
			if end <= 0 {
				i++
				continue
			}
			collect(i, i+end+2, color.NRGBA{}, Italic)
			i += end + 2
		case c == '[':
			end := strings.Index(line[i:], "](")
			if end < 0 {
				i++
				continue
			}
			close := strings.IndexByte(line[i+end:], ')')
			if close < 0 {
				i++
				continue
			}
			collect(i, i+end+1, sy.Func, 0)
			collect(i+end+1, i+end+close+1, sy.Comment, 0)
			i += end + close + 1
		default:
			i++
		}
	}
	return spans, state
}

func isWordStart(r rune) bool { return r == '_' || unicode.IsLetter(r) }

func isWordByte(s string, i int) bool {
	r, _ := utf8.DecodeRuneInString(s[i:])
	return r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r)
}

func nextNonSpace(s string, i int) byte {
	for i < len(s) && (s[i] == ' ' || s[i] == '\t') {
		i++
	}
	if i < len(s) {
		return s[i]
	}
	return 0
}

// isKeyAfter tells whether a name or a string that ends at i is a key
func isKeyAfter(s string, i int) bool {
	c := nextNonSpace(s, i)
	return c == ':' || c == '='
}

// --- The languages ------------------------------------------------------------------------

func w(s string) []string { return strings.Fields(s) }

var cLike = []string{"//"}

var languages = []*Language{
	{Name: "Go", Extensions: []string{".go"}, Calls: true, LineComment: cLike, BlockComment: [2]string{"/*", "*/"}, Quotes: `"'`, RawQuotes: "`",
		Keywords:  w("break case chan const continue default defer else fallthrough for func go goto if import interface map package range return select struct switch type var"),
		Types:     w("bool byte complex64 complex128 error float32 float64 int int8 int16 int32 int64 rune string uint uint8 uint16 uint32 uint64 uintptr any comparable"),
		Constants: w("true false nil iota")},
	{Name: "C", Extensions: []string{".c", ".h"}, Calls: true, Preprocessor: true, LineComment: cLike, BlockComment: [2]string{"/*", "*/"}, Quotes: `"'`,
		Keywords:  w("auto break case const continue default do else enum extern for goto if inline register restrict return sizeof static struct switch typedef union volatile while"),
		Types:     w("char double float int long short signed unsigned void bool size_t int8_t int16_t int32_t int64_t uint8_t uint16_t uint32_t uint64_t"),
		Constants: w("NULL true false")},
	{Name: "C++", Extensions: []string{".cpp", ".cc", ".cxx", ".hpp", ".hh", ".hxx"}, Calls: true, Preprocessor: true, LineComment: cLike, BlockComment: [2]string{"/*", "*/"}, Quotes: `"'`,
		Keywords:  w("alignas alignof auto break case catch class const constexpr const_cast continue decltype default delete do dynamic_cast else enum explicit export extern for friend goto if inline mutable namespace new noexcept operator private protected public reinterpret_cast return sizeof static static_assert static_cast struct switch template this throw try typedef typeid typename union using virtual volatile while co_await co_return co_yield concept requires override final"),
		Types:     w("bool char char8_t char16_t char32_t double float int long short signed unsigned void wchar_t size_t string vector map"),
		Constants: w("nullptr true false NULL")},
	{Name: "C#", Extensions: []string{".cs"}, Calls: true, Preprocessor: true, LineComment: cLike, BlockComment: [2]string{"/*", "*/"}, Quotes: `"'`,
		Keywords:  w("abstract as async await base break case catch checked class const continue default delegate do else enum event explicit extern finally fixed for foreach get goto if implicit in interface internal is lock namespace new operator out override params private protected public readonly record ref return sealed set sizeof stackalloc static struct switch this throw try typeof unchecked unsafe using var virtual volatile when where while yield"),
		Types:     w("bool byte char decimal double dynamic float int long object sbyte short string uint ulong ushort void"),
		Constants: w("true false null")},
	{Name: "Java", Extensions: []string{".java"}, Calls: true, Decorators: true, LineComment: cLike, BlockComment: [2]string{"/*", "*/"}, Quotes: `"'`, LongStrings: []string{`"""`},
		Keywords:  w("abstract assert break case catch class const continue default do else enum extends final finally for goto if implements import instanceof interface native new package private protected public record return static strictfp super switch synchronized this throw throws transient try var volatile while yield"),
		Types:     w("boolean byte char double float int long short void String Object Integer"),
		Constants: w("true false null")},
	{Name: "Kotlin", Extensions: []string{".kt", ".kts"}, Calls: true, Decorators: true, LineComment: cLike, BlockComment: [2]string{"/*", "*/"}, Quotes: `"'`, LongStrings: []string{`"""`},
		Keywords:  w("as break class continue do else for fun if in interface is object package return super this throw try typealias val var when while by catch constructor data enum finally get import init inner internal lateinit open override private protected public sealed set suspend"),
		Types:     w("Any Boolean Byte Char Double Float Int Long Nothing Short String Unit"),
		Constants: w("true false null")},
	{Name: "Swift", Extensions: []string{".swift"}, Calls: true, Decorators: true, LineComment: cLike, BlockComment: [2]string{"/*", "*/"}, Quotes: `"`, LongStrings: []string{`"""`},
		Keywords:  w("associatedtype class deinit enum extension fileprivate func import init inout internal let open operator private protocol public rethrows static struct subscript typealias var break case continue default defer do else fallthrough for guard if in repeat return switch where while as catch is throw throws try async await self Self super"),
		Types:     w("Int Double Float String Bool Character Array Dictionary Set Optional Any AnyObject Void"),
		Constants: w("true false nil")},
	{Name: "JavaScript", Extensions: []string{".js", ".mjs", ".cjs", ".jsx"}, Calls: true, LineComment: cLike, BlockComment: [2]string{"/*", "*/"}, Quotes: `"'`, RawQuotes: "`",
		Keywords:  w("async await break case catch class const continue debugger default delete do else export extends finally for from function if import in instanceof let new of return static super switch this throw try typeof var void while with yield"),
		Constants: w("true false null undefined NaN Infinity")},
	{Name: "TypeScript", Extensions: []string{".ts", ".tsx", ".mts"}, Calls: true, Decorators: true, LineComment: cLike, BlockComment: [2]string{"/*", "*/"}, Quotes: `"'`, RawQuotes: "`",
		Keywords:  w("abstract as async await break case catch class const continue declare default delete do else enum export extends finally for from function if implements import in instanceof interface is keyof let namespace new of private protected public readonly return satisfies static super switch this throw try type typeof var void while yield"),
		Types:     w("any boolean never number object string symbol unknown void bigint"),
		Constants: w("true false null undefined")},
	{Name: "Rust", Extensions: []string{".rs"}, Calls: true, LineComment: cLike, BlockComment: [2]string{"/*", "*/"}, Quotes: `"`,
		Keywords:  w("as async await break const continue crate dyn else enum extern fn for if impl in let loop match mod move mut pub ref return self Self static struct super trait type unsafe use where while"),
		Types:     w("bool char f32 f64 i8 i16 i32 i64 i128 isize str u8 u16 u32 u64 u128 usize String Vec Option Result Box"),
		Constants: w("true false None Some Ok Err")},
	{Name: "Python", Extensions: []string{".py", ".pyw"}, Calls: true, Decorators: true, LineComment: []string{"#"}, Quotes: `"'`, LongStrings: []string{`"""`, `'''`},
		Keywords:  w("and as assert async await break class continue def del elif else except finally for from global if import in is lambda nonlocal not or pass raise return try while with yield match case"),
		Types:     w("int float str bool list dict set tuple bytes object type"),
		Constants: w("True False None self cls")},
	{Name: "Ruby", Extensions: []string{".rb"}, Calls: true, LineComment: []string{"#"}, Quotes: `"'`,
		Keywords:  w("alias and begin break case class def defined? do else elsif end ensure for if in module next not or redo rescue retry return self super then undef unless until when while yield require attr_accessor"),
		Constants: w("true false nil")},
	{Name: "PHP", Extensions: []string{".php"}, Calls: true, Variables: true, LineComment: []string{"//", "#"}, BlockComment: [2]string{"/*", "*/"}, Quotes: `"'`,
		Keywords:  w("abstract and array as break callable case catch class clone const continue declare default do echo else elseif empty enddeclare endfor endforeach endif endswitch endwhile extends final finally fn for foreach function global goto if implements include instanceof insteadof interface isset list match namespace new or print private protected public readonly require return static switch throw trait try unset use var while yield"),
		Constants: w("true false null TRUE FALSE NULL")},
	{Name: "Lua", Extensions: []string{".lua"}, Calls: true, LineComment: []string{"--"}, Quotes: `"'`,
		Keywords:  w("and break do else elseif end for function goto if in local not or repeat return then until while"),
		Constants: w("true false nil")},
	{Name: "SQL", Extensions: []string{".sql"}, NoCase: true, Calls: true, LineComment: []string{"--"}, BlockComment: [2]string{"/*", "*/"}, Quotes: `'"`,
		Keywords:  w("select from where and or not insert into values update set delete create table view index drop alter add column primary key foreign references join inner left right outer full on group by order having limit offset union all distinct as case when then else end in is like between exists with returning begin commit rollback transaction grant revoke default unique check constraint"),
		Types:     w("int integer bigint smallint decimal numeric real float double varchar char text date time timestamp boolean blob json uuid serial"),
		Constants: w("null true false")},
	{Name: "Shell", Extensions: []string{".sh", ".bash", ".zsh", ".command"}, Variables: true, LineComment: []string{"#"}, Quotes: `"'`,
		Keywords:  w("if then else elif fi case esac for while until do done in function select return break continue exit export local readonly declare unset shift source alias echo cd set"),
		Constants: w("true false")},
	{Name: "PowerShell", Extensions: []string{".ps1", ".psm1"}, NoCase: true, Variables: true, LineComment: []string{"#"}, BlockComment: [2]string{"<#", "#>"}, Quotes: `"'`,
		Keywords:  w("begin break catch class continue data do dynamicparam else elseif end exit filter finally for foreach from function if in param process return switch throw trap try until using var while"),
		Constants: w("$true $false $null")},
	{Name: "JSON", Extensions: []string{".json", ".jsonc"}, Keys: true, LineComment: cLike, BlockComment: [2]string{"/*", "*/"}, Quotes: `"`,
		Constants: w("true false null")},
	{Name: "YAML", Extensions: []string{".yaml", ".yml"}, Keys: true, LineComment: []string{"#"}, Quotes: `"'`,
		Constants: w("true false null yes no on off ~")},
	{Name: "TOML", Extensions: []string{".toml", ".ini", ".cfg", ".conf"}, Keys: true, LineComment: []string{"#", ";"}, Quotes: `"'`, LongStrings: []string{`"""`, `'''`},
		Constants: w("true false")},
	{Name: "HTML", Extensions: []string{".html", ".htm", ".xhtml", ".vue", ".svelte"}, Markup: true},
	{Name: "XML", Extensions: []string{".xml", ".svg", ".xsd", ".xsl", ".plist", ".csproj"}, Markup: true},
	{Name: "CSS", Extensions: []string{".css", ".scss", ".less"}, Keys: true, BlockComment: [2]string{"/*", "*/"}, LineComment: nil, Quotes: `"'`, Variables: true,
		Keywords: w("important media import supports keyframes from to and not only"),
		Types:    w("px em rem vh vw deg ms s fr")},
	{Name: "Markdown", Extensions: []string{".md", ".markdown"}, Markdown: true},
	{Name: "Dockerfile", Extensions: []string{"Dockerfile", ".dockerfile"}, NoCase: true, Variables: true, LineComment: []string{"#"}, Quotes: `"'`,
		Keywords: w("FROM RUN CMD LABEL EXPOSE ENV ADD COPY ENTRYPOINT VOLUME USER WORKDIR ARG ONBUILD STOPSIGNAL HEALTHCHECK SHELL AS")},
	{Name: "Makefile", Extensions: []string{"Makefile", "makefile", "GNUmakefile", ".mk"}, Variables: true, LineComment: []string{"#"}, Quotes: `"'`,
		Keywords: w("ifeq ifneq ifdef ifndef else endif include define endef export override")},
}

// Languages are the languages the library knows
func Languages() []*Language { return languages }

// LanguageFor is the language of a file by its name, nil if none is known
func LanguageFor(filename string) *Language {
	base := filepath.Base(filename)
	ext := strings.ToLower(filepath.Ext(base))
	for _, l := range languages {
		for _, e := range l.Extensions {
			if e == base || strings.HasPrefix(e, ".") && e == ext {
				return l
			}
		}
	}
	return nil
}

// LanguageNamed is a language of the library by its name ("Go",
// "Python"...), in any case; nil if none
func LanguageNamed(name string) *Language {
	for _, l := range languages {
		if strings.EqualFold(l.Name, name) {
			return l
		}
	}
	return nil
}

// --- The states of the lines of a document --------------------------------------------------

// langCache is where each line of a document starts, for a language
type langCache struct {
	lang   *Language
	states []uint16 // states[i]: at the start of line i; valid for i < valid
	valid  int
}

// syntax is the theme's colours of code
func (c *Ctx) syntax() *Syntax {
	sy := c.theme.Syntax
	if sy == (Syntax{}) {
		sy = defaultSyntax(c.theme.Dark)
	}
	return &sy
}

// langSpans colours the line l of the document in the language
func (c *Ctx) langSpans(d *TextDoc, lang *Language, l int) []Span {
	lc := d.lang
	if lc == nil || lc.lang != lang {
		lc = &langCache{lang: lang, states: []uint16{lsNone}, valid: 1}
		d.lang = lc
	}
	sy := c.syntax()
	lc.valid = max(1, min(lc.valid, len(lc.states)))
	for lc.valid <= l && lc.valid < len(d.lines)+1 {
		k := lc.valid - 1
		_, end := lang.highlight(d.lines[k], lc.states[k], sy)
		if lc.valid < len(lc.states) {
			lc.states[lc.valid] = end
		} else {
			lc.states = append(lc.states, end)
		}
		lc.valid++
	}
	if l >= len(lc.states) {
		return nil
	}
	spans, _ := lang.highlight(d.lines[l], lc.states[l], sy)
	return spans
}
