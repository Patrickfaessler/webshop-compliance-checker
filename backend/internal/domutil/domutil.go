// Package domutil has small helpers for rules that inspect rendered HTML.
package domutil

import (
	"fmt"
	"strings"

	"golang.org/x/net/html"
)

// Parse parses an HTML document. Parsing never fails for real-world markup; on error it returns nil.
func Parse(src string) *html.Node {
	doc, err := html.Parse(strings.NewReader(src))
	if err != nil {
		return nil
	}
	return doc
}

// Walk visits n and its descendants in document order. If fn returns false the subtree is skipped.
func Walk(n *html.Node, fn func(*html.Node) bool) {
	if n == nil {
		return
	}
	if !fn(n) {
		return
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		Walk(c, fn)
	}
}

// Attr returns the attribute value and whether it is present.
func Attr(n *html.Node, key string) (string, bool) {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val, true
		}
	}
	return "", false
}

// IsElement reports whether n is an element with one of the given tag names.
func IsElement(n *html.Node, tags ...string) bool {
	if n.Type != html.ElementNode {
		return false
	}
	for _, t := range tags {
		if n.Data == t {
			return true
		}
	}
	return false
}

// Text returns the concatenated text content of n.
func Text(n *html.Node) string {
	var b strings.Builder
	Walk(n, func(c *html.Node) bool {
		if c.Type == html.TextNode {
			b.WriteString(c.Data)
		}
		return true
	})
	return b.String()
}

// VisibleText is Text without script, style, noscript, template and svg content: the words a visitor reads.
// Text nodes are joined with spaces so words of neighbouring elements do not merge.
func VisibleText(n *html.Node) string {
	var b strings.Builder
	Walk(n, func(c *html.Node) bool {
		if IsElement(c, "script", "style", "noscript", "template", "svg", "head") {
			return false
		}
		if c.Type == html.TextNode {
			b.WriteString(c.Data)
			b.WriteByte(' ')
		}
		return true
	})
	return b.String()
}

// Hidden reports whether n (or an ancestor) is hidden from all users by markup we can see without
// computed styles: `hidden` attribute, aria-hidden="true" or inline display:none / visibility:hidden.
// Limitation: stylesheet rules are not evaluated.
//
// Content of a <template> is never part of the document and always counts as hidden (W1).
func Hidden(n *html.Node) bool { return hidden(n, false) }

func hidden(n *html.Node, ignoreAria bool) bool {
	for p := n; p != nil; p = p.Parent {
		if p.Type != html.ElementNode {
			continue
		}
		if p != n && p.Data == "template" {
			return true
		}
		if _, ok := Attr(p, "hidden"); ok {
			return true
		}
		if v, _ := Attr(p, "aria-hidden"); !ignoreAria && strings.EqualFold(strings.TrimSpace(v), "true") {
			return true
		}
		if st, ok := Attr(p, "style"); ok {
			s := strings.ToLower(strings.ReplaceAll(st, " ", ""))
			if strings.Contains(s, "display:none") || strings.Contains(s, "visibility:hidden") {
				return true
			}
		}
	}
	return false
}

// HiddenMark is the attribute the crawler sets on elements the browser does not render (W1).
const HiddenMark = "data-wcc-hidden"

// NotRendered reports whether n is not shown on the captured page: Hidden, marked by the crawler (on n or an
// ancestor), or, also without a browser, inside a closed <dialog> or the fallback content of <video>, <audio> or
// <object>. Headings and images are judged only when rendered (A2, A4); form fields keep being judged when merely
// hidden, because they can be opened (A3).
func NotRendered(n *html.Node) bool { return notRendered(n, false) }

// ShownButAriaHidden reports whether n is rendered on screen but hidden from assistive technology by aria-hidden
// (on n or an ancestor): sighted users see it, screen reader users do not (fieldtest-1 W5, A4 h1-aria-hidden).
func ShownButAriaHidden(n *html.Node) bool { return NotRendered(n) && !notRendered(n, true) }

func notRendered(n *html.Node, ignoreAria bool) bool {
	if hidden(n, ignoreAria) {
		return true
	}
	for p := n; p != nil; p = p.Parent {
		if p.Type != html.ElementNode {
			continue
		}
		if v, ok := Attr(p, HiddenMark); ok && v == "1" {
			return true
		}
		if p == n {
			continue
		}
		if p.Data == "dialog" {
			if _, open := Attr(p, "open"); !open {
				return true
			}
		}
		if (p.Data == "video" || p.Data == "audio" || p.Data == "object") && n.Data != "source" && n.Data != "track" {
			return true
		}
	}
	return false
}

// StripHiddenMark removes the crawler's W1 mark from an HTML snippet and reports whether it was there.
func StripHiddenMark(s string) (string, bool) {
	m := " " + HiddenMark + `="1"`
	if !strings.Contains(s, m) {
		return s, false
	}
	return strings.ReplaceAll(s, m, ""), true
}

// Selector builds a CSS selector path such as `html > body > main > h3:nth-of-type(2)`.
// An element with an id gets `#id` and ends the path.
func Selector(n *html.Node) string {
	var parts []string
	for p := n; p != nil && p.Type == html.ElementNode; p = p.Parent {
		if id, ok := Attr(p, "id"); ok && id != "" {
			parts = append(parts, "#"+CSSEscapeIdent(id)) // RP-3b
			break
		}
		seg := p.Data
		if p.Parent != nil && p.Data != "html" && p.Data != "body" && p.Data != "head" {
			idx, same := 0, 0
			for s := p.Parent.FirstChild; s != nil; s = s.NextSibling {
				if s.Type == html.ElementNode && s.Data == p.Data {
					same++
					if s == p {
						idx = same
					}
				}
			}
			if same > 1 {
				seg = fmt.Sprintf("%s:nth-of-type(%d)", p.Data, idx)
			}
		}
		parts = append(parts, seg)
	}
	for i, j := 0, len(parts)-1; i < j; i, j = i+1, j-1 {
		parts[i], parts[j] = parts[j], parts[i]
	}
	return strings.Join(parts, " > ")
}

// OpeningTag rebuilds the opening tag of n for finding snippets.
func OpeningTag(n *html.Node) string {
	var b strings.Builder
	b.WriteString("<" + n.Data)
	for _, a := range n.Attr {
		if a.Key == HiddenMark {
			continue
		}
		b.WriteString(fmt.Sprintf(` %s="%s"`, a.Key, a.Val))
	}
	b.WriteString(">")
	return b.String()
}

// CSSEscapeIdent escapes s as a CSS identifier, following the CSSOM CSS.escape() algorithm (RP-3b).
func CSSEscapeIdent(s string) string {
	rs := []rune(s)
	var b strings.Builder
	for i, r := range rs {
		switch {
		case r == 0:
			b.WriteRune('\uFFFD')
		case (r >= 0x01 && r <= 0x1F) || r == 0x7F,
			i == 0 && r >= '0' && r <= '9',
			i == 1 && r >= '0' && r <= '9' && rs[0] == '-':
			fmt.Fprintf(&b, "\\%x ", r)
		case i == 0 && r == '-' && len(rs) == 1:
			b.WriteString("\\-")
		case r >= 0x80 || r == '-' || r == '_' || (r >= '0' && r <= '9') || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z'):
			b.WriteRune(r)
		default:
			b.WriteByte('\\')
			b.WriteRune(r)
		}
	}
	return b.String()
}
