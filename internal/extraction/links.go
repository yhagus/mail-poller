package extraction

import (
	"net/url"
	"strings"
	"unicode"
)

// maxLinks is how many links FindLinks returns at most.
const maxLinks = 1000

// Link is a link in a Message.
type Link struct {
	URL  string // As it is written, without the white space around and the line breaks inside.
	Text string // Empty when there is none, for example around an image.
}

// LinkFilter selects links. A field that is empty selects every link.
type LinkFilter struct {
	Domain string // The host of the URL or a parent domain of it, in any case.
	Text   string // Part of the link's text, in any case.
}

// FindLinks returns the HTTP and HTTPS links in a Message that the filter selects, at most
// maxLinks.
//
// First come the links of the HTML in their order: the anchors, and the URLs in the text
// around them. A URL that is the text of an anchor isn't a link of its own. URLs that are
// only in the plain text come after them. Of several links with the same URL only the
// first one is returned, with the first text that any of them has.
func FindLinks(m Message, filter LinkFilter) []Link {
	var all linkList
	if m.HTML != nil {
		content := readHTML(*m.HTML)
		from := 0 // The text before this is done.
		for _, a := range content.anchors {
			address := cleanURL(a.href)
			if hostOf(address) == "" {
				continue // Its text can still have a URL.
			}
			all.addURLs(content.text[from:a.start])
			all.add(Link{address, strings.Join(strings.Fields(content.text[a.start:a.end]), " ")})
			from = a.end
		}
		all.addURLs(content.text[from:])
	}
	if m.Text != nil {
		all.addURLs(*m.Text)
	}

	var selected []Link
	for _, l := range all.links {
		if len(selected) < maxLinks && filter.selects(l) {
			selected = append(selected, l)
		}
	}
	return selected
}

func (f LinkFilter) selects(l Link) bool {
	return (f.Domain == "" || isInDomain(hostOf(l.URL), f.Domain)) &&
		strings.Contains(strings.ToLower(l.Text), strings.ToLower(f.Text))
}

func isInDomain(host, domain string) bool {
	host = strings.ToLower(strings.TrimSuffix(host, "."))
	domain = strings.ToLower(strings.TrimSuffix(domain, "."))
	return host == domain || strings.HasSuffix(host, "."+domain)
}

// linkList has links with different URLs, in the order they were added.
type linkList struct {
	links  []Link
	places map[string]int // In links, by URL.
}

func (l *linkList) add(added Link) {
	if place, ok := l.places[added.URL]; ok {
		if l.links[place].Text == "" {
			l.links[place].Text = added.Text
		}
		return
	}
	if l.places == nil {
		l.places = map[string]int{}
	}
	l.places[added.URL] = len(l.links)
	l.links = append(l.links, added)
}

// addURLs adds the URLs in a text.
func (l *linkList) addURLs(text string) {
	for start, end, ok := nextURL(text, 0); ok; start, end, ok = nextURL(text, end) {
		if address := text[start:end]; hostOf(address) != "" {
			l.add(Link{URL: address})
		}
	}
}

// lineBreaks also has tabs, which can start a line that was broken.
var lineBreaks = strings.NewReplacer("\t", "", "\n", "", "\r", "")

// cleanURL returns the URL in an "href" attribute the way browsers read it.
func cleanURL(href string) string {
	href = lineBreaks.Replace(href)
	return strings.TrimFunc(href, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) })
}

// hostOf returns the host of an HTTP or HTTPS URL, or "" when it is something else. What
// comes after the host can have mistakes, because browsers open such URLs too.
func hostOf(address string) string {
	scheme, rest, _ := strings.Cut(address, "://")
	if !strings.EqualFold(scheme, "https") && !strings.EqualFold(scheme, "http") {
		return ""
	}
	// To a browser, "\" is "/". Otherwise the host of "https://evil.example\@shop.example"
	// would seem to be shop.example.
	if end := strings.IndexAny(rest, `/?#\`); end >= 0 {
		rest = rest[:end]
	}
	parsed, err := url.Parse("https://" + rest)
	if err != nil {
		return ""
	}
	return parsed.Hostname()
}
