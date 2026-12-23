package main

import (
	"html"
	"regexp"
	"strconv"
	"strings"
)

// the documents of MICE are plain text: titles underlined with = or -,
// indented tables and commands, lists, and names in quotes

type document struct {
	Slug  string
	File  string
	Title string
	Lede  string // the first paragraph, as text
	HTML  string
	TOC   []link
}

type textParser struct {
	lines  []string
	at     int
	out    strings.Builder
	doc    *document
	inline func(string) string
}

var (
	listItem = regexp.MustCompile(`^([-*]|\d+\.) +(.*)$`)
	rule     = regexp.MustCompile(`^(=+|-{3,}|(=~)+=?)$`)
)

func isRule(line string, c byte) bool {
	return len(line) >= 3 && strings.Count(line, string(c)) == len(line)
}

// banner skips the drawing some documents open with, keeping the name it
// draws first as the title
func (p *textParser) banner() {
	if len(p.lines) == 0 || !strings.HasPrefix(p.lines[0], "|-") {
		return
	}
	for i, l := range p.lines {
		if strings.HasPrefix(l, "=~") {
			if cells := strings.Split(p.line(1), "|"); len(cells) > 2 {
				p.doc.Title = strings.TrimSpace(cells[1])
			}
			p.at = i + 1
			return
		}
	}
}

func (p *textParser) line(i int) string {
	if i < len(p.lines) {
		return strings.TrimRight(p.lines[i], " \t")
	}
	return ""
}

func (p *textParser) heading(level int, text string) {
	text = strings.TrimSpace(strings.TrimLeft(text, "=# "))
	if p.doc.Title == "" {
		p.doc.Title = text
		return
	}
	id := "s" + strconv.Itoa(len(p.doc.TOC)+1)
	p.doc.TOC = append(p.doc.TOC, link{text, "#" + id})
	tag := "h" + strconv.Itoa(level)
	p.out.WriteString("<" + tag + ` id="` + id + `">` + p.inline(text) + "</" + tag + ">\n")
}

// block takes the lines of an indented or fenced block
func (p *textParser) pre(lines []string) {
	p.out.WriteString("<pre>" + html.EscapeString(strings.Join(lines, "\n")) + "</pre>\n")
}

func (p *textParser) fenced() {
	p.at++
	var body []string
	for p.at < len(p.lines) && !strings.HasPrefix(strings.TrimSpace(p.lines[p.at]), "```") {
		body = append(body, p.line(p.at))
		p.at++
	}
	p.at++
	p.pre(body)
}

func indented(l string) bool { return strings.HasPrefix(l, "  ") || strings.HasPrefix(l, "\t") }

func (p *textParser) indented() {
	var body []string
	for p.at < len(p.lines) {
		l := p.line(p.at)
		// a blank line ends the block unless more of it follows
		if l == "" && !indented(p.line(p.at+1)) {
			break
		}
		if l != "" && !indented(l) {
			break
		}
		body = append(body, l)
		p.at++
	}
	p.pre(body)
}

func (p *textParser) list() {
	tag := "ul"
	if l := p.line(p.at); l != "" && l[0] >= '0' && l[0] <= '9' {
		tag = "ol"
	}
	p.out.WriteString("<" + tag + ">\n")
	for p.at < len(p.lines) {
		m := listItem.FindStringSubmatch(p.line(p.at))
		if m == nil {
			break
		}
		item := []string{m[2]}
		for p.at++; indented(p.line(p.at)); p.at++ {
			item = append(item, strings.TrimSpace(p.line(p.at)))
		}
		p.out.WriteString("<li>" + p.inline(strings.Join(item, " ")) + "</li>\n")
		if p.line(p.at) == "" && listItem.MatchString(p.line(p.at+1)) {
			p.at++
		}
	}
	p.out.WriteString("</" + tag + ">\n")
}

func (p *textParser) paragraph() {
	var para []string
	for p.at < len(p.lines) {
		l := p.line(p.at)
		next := p.line(p.at + 1)
		if l == "" || indented(l) || strings.HasPrefix(l, "```") || listItem.MatchString(l) || isRule(next, '-') || isRule(next, '=') {
			break
		}
		para = append(para, l)
		p.at++
	}
	text := strings.Join(para, " ")
	if p.doc.Lede == "" {
		p.doc.Lede = strings.ReplaceAll(text, "'", "")
	}
	p.out.WriteString("<p>" + p.inline(text) + "</p>\n")
}

func (p *textParser) parse() {
	p.banner()
	for p.at < len(p.lines) {
		l, next := p.line(p.at), p.line(p.at+1)
		switch {
		case l == "" || rule.MatchString(l):
			p.at++
		case strings.HasPrefix(l, "```"):
			p.fenced()
		case strings.HasPrefix(l, "=== "):
			p.heading(2, l)
			p.at++
		case isRule(next, '='), isRule(next, '-') && !indented(l):
			level := 2
			if isRule(next, '-') {
				level = 3
			}
			p.heading(level, l)
			p.at += 2
		case strings.HasPrefix(l, "#"):
			p.heading(min(3, 1+len(l)-len(strings.TrimLeft(l, "#"))), l)
			p.at++
		case indented(l):
			p.indented()
		case listItem.MatchString(l):
			p.list()
		default:
			p.paragraph()
		}
	}
	p.doc.HTML = p.out.String()
}

var (
	quoted = regexp.MustCompile(`(^|[\s(\[])'([^'\n]{1,80}?)'($|[\s.,:;)\]?!])`)
	ticked = regexp.MustCompile("`([^`]+)`")
	strong = regexp.MustCompile(`\*\*([^*]+)\*\*`)
	docRef = regexp.MustCompile(`(^|[\s(])((?:docs/|ports/)?(?:README|[A-Z]{3,})\.(?:txt|md))`)
	web    = regexp.MustCompile(`https?://[^\s<>"')]+[^\s<>"').,:;]`)
)

// inlineFor marks up one run of text; refs gives the page of a document by the
// name the text uses for it
func inlineFor(refs map[string]string) func(string) string {
	return func(text string) string {
		// escaping leaves quotes as they are here, so that they can be matched
		s := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;").Replace(text)
		s = web.ReplaceAllString(s, `<a href="$0">$0</a>`)
		s = ticked.ReplaceAllString(s, "<code>$1</code>")
		s = strong.ReplaceAllString(s, "<strong>$1</strong>")
		// twice, as two quoted names may share the space between them
		for range 2 {
			s = quoted.ReplaceAllString(s, "$1<code>$2</code>$3")
		}
		return docRef.ReplaceAllStringFunc(s, func(a string) string {
			m := docRef.FindStringSubmatch(a)
			name := m[2][strings.LastIndex(m[2], "/")+1:]
			if url := refs[name]; url != "" {
				return m[1] + `<a href="` + url + `">` + m[2] + "</a>"
			}
			return a
		})
	}
}

func parseDocument(slug, file, text string, refs map[string]string) *document {
	d := &document{Slug: slug, File: file}
	p := &textParser{lines: strings.Split(text, "\n"), doc: d, inline: inlineFor(refs)}
	p.parse()
	return d
}
