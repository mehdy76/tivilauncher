package news

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"html"
	"io"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	maxItems    = 40 // of a feed
	maxTitle    = 200
	maxSummary  = 420
	maxText     = 64 << 10 // of one element, before it is cleaned
	maxName     = 40
	mediaSpace  = "http://search.yahoo.com/mrss/"
	itunesSpace = "http://www.itunes.com/dtds/podcast-1.0.dtd"
)

var errNotFeed = errors.New("not a feed")

// item is one piece of news as its feed tells it, cleaned.
type item struct {
	Title     string    `json:"title"`
	Summary   string    `json:"summary,omitempty"`
	Image     string    `json:"image,omitempty"`
	URL       string    `json:"url"`
	Published time.Time `json:"published,omitzero"`
	// Seen is when it first appeared, to place those without a date.
	Seen time.Time `json:"seen"`
}

func (i item) when() time.Time {
	if i.Published.IsZero() {
		return i.Seen
	}
	return i.Published
}

func (i item) id() string {
	sum := sha256.Sum256([]byte(canonical(i.URL)))
	return hex.EncodeToString(sum[:8])
}

// draft gathers what an element of a feed says.
type draft struct {
	title, link, guid, summary, content, published, updated string
	image                                                   string
	score                                                   int // of the image
}

// offer keeps the best of the pictures that are offered.
func (d *draft) offer(address string, score int) {
	if address != "" && score > d.score {
		d.image, d.score = address, score
	}
}

var (
	imageTag  = regexp.MustCompile(`(?is)<img\b[^>]*>`)
	attribute = regexp.MustCompile(`(?is)\s(src|width|height)\s*=\s*("[^"]*"|'[^']*'|[^\s>]+)`)
	picture   = regexp.MustCompile(`(?i)\.(jpe?g|png|webp|gif|avif)($|\?)`)
	pixel     = regexp.MustCompile(`(?i)(pixel|tracker|tracking|stats\.|/stat/|feedburner|doubleclick|1x1|spacer|emoji|smilies|gravatar)`)
)

// firstImage is the first picture of a piece of HTML that is not a counter.
func firstImage(text string) string {
	for _, tag := range imageTag.FindAllString(text, 10) {
		var src string
		tiny := false
		for _, m := range attribute.FindAllStringSubmatch(tag, -1) {
			value := strings.Trim(m[2], `"'`)
			if strings.EqualFold(m[1], "src") {
				src = strings.ReplaceAll(value, "&amp;", "&")
			} else if n, err := strconv.Atoi(value); err == nil && n < 48 {
				tiny = true
			}
		}
		if src != "" && !tiny && !pixel.MatchString(src) && !strings.HasPrefix(src, "data:") {
			return src
		}
	}
	return ""
}

// document is what was read of a feed.
type document struct {
	title string
	items []item
}

// parse reads RSS 2.0, RSS 1.0 or Atom. base is the address it came from, and
// local the machine of the home network it may point to. A feed that breaks
// half way gives what comes before.
func parse(data []byte, contentType string, base *url.URL, local string, now time.Time) (document, error) {
	decoder := xml.NewDecoder(bytes.NewReader(toUTF8(data, contentType)))
	decoder.Strict = false
	decoder.Entity = xml.HTMLEntity
	decoder.CharsetReader = func(_ string, input io.Reader) (io.Reader, error) { return input, nil } // done
	var doc document
	root, depth := "", 0
	seen := map[string]bool{}
	for len(doc.items) < maxItems {
		token, err := decoder.Token()
		if err != nil {
			break
		}
		switch t := token.(type) {
		case xml.EndElement:
			depth--
		case xml.StartElement:
			depth++
			name := strings.ToLower(t.Name.Local)
			if root == "" {
				if name != "rss" && name != "feed" && name != "rdf" {
					return document{}, errNotFeed
				}
				root = name
				continue
			}
			switch {
			case name == "item" || name == "entry":
				d := read(decoder, t)
				depth--
				if it, ok := d.item(base, local, now); ok && !seen[canonical(it.URL)] {
					seen[canonical(it.URL)] = true
					doc.items = append(doc.items, it)
				}
			// The title of the feed, not that of its picture.
			case name == "title" && doc.title == "" && (depth == 2 && root == "feed" || depth == 3):
				doc.title = cut(siteName(plain(text(decoder))), maxName)
				depth--
			case name == "image" || name == "textinput":
				if decoder.Skip() != nil {
					return doc, nil
				}
				depth--
			}
		}
	}
	if root == "" {
		return document{}, errNotFeed
	}
	return doc, nil
}

// siteName drops the slogan that follows many names.
func siteName(title string) string {
	for _, separator := range []string{" - ", " | ", " – ", " — ", " : "} {
		if name, _, found := strings.Cut(title, separator); found && len([]rune(name)) > 2 {
			title = name
		}
	}
	return title
}

// text is all that an element holds, up to its end.
func text(decoder *xml.Decoder) string {
	var out strings.Builder
	for depth := 1; depth > 0; {
		token, err := decoder.Token()
		if err != nil {
			break
		}
		switch t := token.(type) {
		case xml.StartElement:
			depth++
			out.WriteByte(' ')
		case xml.EndElement:
			depth--
		case xml.CharData:
			if out.Len() < maxText {
				out.Write(t[:min(len(t), maxText)])
			}
		}
	}
	return out.String()
}

// read gathers an item, whose start was just read.
func read(decoder *xml.Decoder, start xml.StartElement) draft {
	var d draft
	for _, a := range start.Attr {
		// RSS 1.0 also names the page on the item.
		if a.Name.Local == "about" {
			d.guid = a.Value
		}
	}
	// into is the field that receives the text, up to the end of element.
	var into *string
	var buffer strings.Builder
	depth, field := 1, 0
	for depth > 0 {
		token, err := decoder.Token()
		if err != nil {
			break
		}
		switch t := token.(type) {
		case xml.CharData:
			if into != nil && buffer.Len() < maxText {
				buffer.Write(t[:min(len(t), maxText)])
			}
		case xml.EndElement:
			if into != nil && depth == field {
				if *into == "" {
					*into = strings.TrimSpace(buffer.String())
				}
				into = nil
			}
			depth--
		case xml.StartElement:
			depth++
			name := strings.ToLower(t.Name.Local)
			attr := func(key string) string {
				for _, a := range t.Attr {
					if strings.EqualFold(a.Name.Local, key) {
						return a.Value
					}
				}
				return ""
			}
			media := t.Name.Space == mediaSpace || t.Name.Space == "media"
			switch {
			case media && (name == "content" || name == "thumbnail"):
				address, kind := attr("url"), attr("type")+" "+attr("medium")
				if name == "thumbnail" || strings.Contains(kind, "image") || strings.TrimSpace(kind) == "" && picture.MatchString(address) {
					width, _ := strconv.Atoi(attr("width"))
					d.offer(address, 10+min(max(width, 0), 4000))
				}
			case name == "enclosure" || name == "link" && attr("rel") == "enclosure":
				address := attr("url") + attr("href")
				if strings.HasPrefix(attr("type"), "image/") || attr("type") == "" && picture.MatchString(address) {
					d.offer(address, 500) // between a small picture and a large one
				}
			case t.Name.Space == itunesSpace && name == "image":
				d.offer(attr("href"), 5)
			case name == "img":
				// Inside an Atom content written as XHTML.
				d.offer(firstImage(`<img src="`+attr("src")+`">`), 2)
			case media || t.Name.Space == itunesSpace:
			case into != nil:
				buffer.WriteByte(' ')
			case depth > 2:
			case name == "link" && attr("href") != "":
				if rel := attr("rel"); rel == "" || rel == "alternate" {
					d.link = attr("href")
				}
			default:
				target := map[string]*string{
					"title": &d.title, "link": &d.link, "guid": &d.guid, "id": &d.guid,
					"description": &d.summary, "summary": &d.summary, "encoded": &d.content, "content": &d.content,
					"pubdate": &d.published, "published": &d.published, "issued": &d.published, "date": &d.published,
					"updated": &d.updated, "modified": &d.updated,
				}[name]
				if target != nil {
					into, field = target, depth
					buffer.Reset()
				}
			}
		}
	}
	return d
}

// withoutTitle drops the title that some repeat at the start of the summary,
// after the name of their site.
func withoutTitle(summary, title string) string {
	if i := strings.Index(summary, title); i >= 0 && i < 40 {
		return strings.TrimLeft(summary[i+len(title):], " .:-–—")
	}
	return summary
}

// item cleans a draft, and reports whether it can be shown.
func (d draft) item(base *url.URL, local string, now time.Time) (item, bool) {
	link := d.link
	if link == "" && strings.Contains(d.guid, "://") {
		link = d.guid
	}
	it := item{URL: reachable(web(link, base), local), Title: cut(plain(d.title), maxTitle), Seen: now}
	if it.URL == "" || it.Title == "" {
		return item{}, false
	}
	summary := d.summary
	if plain(summary) == "" {
		summary = d.content
	}
	it.Summary = summarize(withoutTitle(plain(summary), it.Title), maxSummary)
	if it.Summary == it.Title {
		it.Summary = ""
	}
	page, _ := url.Parse(it.URL)
	for _, body := range []string{d.content, d.summary} {
		d.offer(firstImage(body), 1)
	}
	it.Image = reachable(web(html.UnescapeString(d.image), page), local)
	for _, date := range []string{d.published, d.updated} {
		if t := parseDate(date); !t.IsZero() {
			// A clock or a zone that is wrong must not keep it on top for ever.
			if t.After(now) {
				t = now
			}
			it.Published = t.Truncate(time.Second)
			break
		}
	}
	return it, true
}
