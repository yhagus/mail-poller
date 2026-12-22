package extraction

import (
	"cmp"
	"strings"
	"unicode"

	"golang.org/x/net/html"
)

// HTMLText returns the text in HTML that a reader sees, for a Message without plain text.
//
// Block elements, such as paragraphs and table rows, are separated by a blank line, the
// cells of a table row by a tab, and <br> ends a line. Inline elements separate nothing:
// "<b>48</b><b>29</b>" is "4829". Other white space becomes one space, and invisible
// characters are left out.
//
// Comments, scripts, styles, the title and hidden elements are left out too. Hidden means
// a "hidden" attribute, or "display:none" or "visibility:hidden" in a "style" attribute.
// That covers most preheaders, the hidden first lines that mail apps show in a list of
// Messages. Style sheets aren't applied.
func HTMLText(source string) string {
	return readHTML(source).text
}

// page is what a reader sees of HTML, and the links in it.
type page struct {
	text    string
	anchors []anchor // In the order of the HTML. They don't overlap.
}

// anchor is an <a> element with an "href" attribute. One in a hidden element is included,
// without its text.
type anchor struct {
	href       string
	start, end int // The place of its text in the text of the page.
}

// readHTML reads HTML tag by tag. It doesn't build a tree, because that can take far more
// time and memory than the size of the HTML suggests.
func readHTML(source string) page {
	var text textWriter
	var skipped skippedElement
	var anchors []anchor
	inAnchor := false // Whether the last one is still open.
	endAnchor := func() {
		if inAnchor {
			anchors[len(anchors)-1].end = text.Len()
			inAnchor = false
		}
	}
	tokens := html.NewTokenizer(strings.NewReader(source))
	for {
		switch tokens.Next() {
		case html.ErrorToken: // The end. Reading a string has no other errors.
			endAnchor()
			return page{text.String(), anchors}

		case html.TextToken:
			if !skipped.isOpen() {
				text.write(string(tokens.Text()))
			}

		case html.StartTagToken, html.SelfClosingTagToken:
			tagName, hasAttributes := tokens.TagName()
			name := string(tagName)
			var read attributes
			if hasAttributes {
				read = readAttributes(tokens)
			}
			skipped.start(name, read.isHidden)
			if !skipped.isOpen() {
				text.separate(separatorOf(name))
			}
			if name == "a" {
				endAnchor() // Anchors can't be inside each other.
				if read.href != "" {
					anchors = append(anchors, anchor{href: read.href, start: text.Len()})
					inAnchor = true
				}
			}

		case html.EndTagToken:
			tagName, _ := tokens.TagName()
			name := string(tagName)
			if !skipped.isOpen() {
				text.separate(separatorOf(name))
			}
			skipped.end(name)
			if name == "a" {
				endAnchor()
			}
		}
	}
}

// attributes are the attributes of a tag that matter here.
type attributes struct {
	href     string
	isHidden bool
}

func readAttributes(tokens *html.Tokenizer) attributes {
	var read attributes
	for more := true; more; {
		var name, value []byte
		name, value, more = tokens.TagAttr()
		switch string(name) {
		case "href":
			read.href = cmp.Or(read.href, string(value)) // The first one counts.
		case "hidden":
			read.isHidden = true
		case "style":
			read.isHidden = read.isHidden || hides(string(value))
		}
	}
	return read
}

// hides reports whether a "style" attribute hides its element. The last declaration of a
// property counts.
func hides(style string) bool {
	var notDisplayed, invisible bool
	for declaration := range strings.SplitSeq(style, ";") {
		property, value, _ := strings.Cut(declaration, ":")
		value, _, _ = strings.Cut(value, "!") // "!important"
		value = strings.TrimSpace(value)
		switch strings.ToLower(strings.TrimSpace(property)) {
		case "display":
			notDisplayed = strings.EqualFold(value, "none")
		case "visibility":
			invisible = strings.EqualFold(value, "hidden")
		}
	}
	return notDisplayed || invisible
}

// skippedElement is an element that a reader doesn't see. It is the zero value outside of
// one.
type skippedElement struct {
	name  string
	depth int // How many elements with this name are open, the skipped one included.
}

func (s *skippedElement) isOpen() bool {
	return s.depth > 0
}

func (s *skippedElement) start(name string, isHidden bool) {
	switch {
	case voidElements[name]:
	case s.isOpen():
		if name == s.name {
			s.depth++
		}
	case isHidden || unseenElements[name]:
		*s = skippedElement{name, 1}
	}
}

func (s *skippedElement) end(name string) {
	if s.isOpen() && name == s.name {
		s.depth--
	}
}

var (
	// unseenElements have content that mail apps don't show as text.
	unseenElements = setOf("title", "style", "script", "template", "noscript", "noframes", "noembed", "iframe")

	// voidElements have no content and no end tag.
	voidElements = setOf("area", "base", "br", "col", "embed", "hr", "img", "input", "link", "meta", "source", "track", "wbr")

	blockElements = setOf("address", "article", "aside", "blockquote", "body", "caption", "center", "dd", "details", "dialog",
		"div", "dl", "dt", "fieldset", "figcaption", "figure", "footer", "form", "h1", "h2", "h3", "h4", "h5", "h6", "header",
		"hr", "legend", "li", "main", "menu", "nav", "ol", "option", "p", "pre", "section", "summary", "table", "tbody", "tfoot",
		"thead", "tr", "ul")
)

// separator is what stands between two pieces of text. A higher one replaces a lower one.
type separator int

const (
	noSeparator separator = iota
	space
	cell
	newLine
	paragraph
)

var separators = map[separator]string{space: " ", cell: "\t", newLine: "\n", paragraph: "\n\n"}

// separatorOf returns what an element puts between the text around and inside it.
func separatorOf(element string) separator {
	switch {
	case blockElements[element]:
		return paragraph
	case element == "br":
		return newLine
	case element == "td" || element == "th":
		return cell
	}
	return noSeparator
}

// textWriter collects the text of HTML. Separators are written only between pieces of
// text, never at the start or the end.
type textWriter struct {
	strings.Builder
	pending separator
}

func (w *textWriter) separate(s separator) {
	if s == newLine && w.pending == newLine {
		s = paragraph // "<br><br>" leaves a blank line.
	}
	w.pending = max(w.pending, s)
}

func (w *textWriter) write(text string) {
	for _, r := range text {
		switch {
		case unicode.IsSpace(r):
			w.separate(space)
		case unicode.Is(unicode.Cf, r):
		default:
			if w.Len() > 0 {
				w.WriteString(separators[w.pending])
			}
			w.pending = noSeparator
			w.WriteRune(r)
		}
	}
}
