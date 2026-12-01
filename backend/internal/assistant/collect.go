package assistant

import (
	"fmt"
	"net/url"
	"strings"

	"golang.org/x/net/html"

	"compliancechecker/internal/domutil"
	"compliancechecker/internal/legal"
	"compliancechecker/internal/lexicon"
	"compliancechecker/internal/rules"
	"compliancechecker/internal/rules/a2"
)

// Collect picks the items of all checks from the pages (AI-1a, AI-1b, AI-1c) and counts those over the cap.
// Items of the A checks come in page order, start page first; legal pages are the ones R1/R2/R5 find.
func Collect(in rules.Input, images ImageFunc) (items []Item, beyond map[string]int) {
	beyond = map[string]int{}
	count := map[string]int{}
	add := func(it Item) {
		if count[it.Check] >= MaxItems {
			beyond[it.Check]++
			return
		}
		count[it.Check]++
		it.ID = fmt.Sprintf("%s-%d", strings.ToLower(strings.TrimPrefix(it.Check, "AI-")), count[it.Check])
		items = append(items, it)
	}

	var a2s, a3s, a7s []Item
	for _, p := range in.Pages {
		if p.Empty {
			continue
		}
		doc := domutil.Parse(p.HTML)
		title := pageTitle(doc)
		domutil.Walk(doc, func(n *html.Node) bool {
			if n.Type != html.ElementNode {
				return true
			}
			if domutil.IsElement(n, "script", "style", "noscript", "template", "head") || domutil.NotRendered(n) {
				return false
			}
			sel := domutil.Selector(n)
			switch {
			case domutil.IsElement(n, "img"):
				raw, _ := domutil.Attr(n, "alt")
				alt := collapse(raw)
				if alt == "" || a2.FileNameAlt(alt) { // AI-1a, AI-1b
					break
				}
				it := Item{Check: CheckA2, PageURL: p.URL, Selector: sel, Snippet: openingTag(n), RawAlt: raw, Text: alt, Context: map[string]string{"title": title}}
				if a := ancestor(n, "a"); a != nil {
					if href, ok := domutil.Attr(a, "href"); ok {
						it.Context["href"] = absolute(p.URL, href)
					}
				}
				if images != nil {
					it.Image = images(p.URL, sel)
				}
				a2s = append(a2s, it)
			case isField(n):
				label := fieldLabel(doc, n)
				if label == "" {
					break
				}
				ctx := map[string]string{"type": fieldType(n)}
				for _, k := range []string{"name", "placeholder"} {
					if v, ok := domutil.Attr(n, k); ok && v != "" {
						ctx[k] = v
					}
				}
				if h := formHeading(n); h != "" {
					ctx["heading"] = h
				}
				a3s = append(a3s, Item{Check: CheckA3, PageURL: p.URL, Selector: sel, Text: label, Context: ctx})
			case isControl(n):
				name := controlName(n)
				if name == "" {
					break
				}
				ctx := map[string]string{"element": n.Data}
				if href, ok := domutil.Attr(n, "href"); ok && domutil.IsElement(n, "a") {
					ctx["href"] = absolute(p.URL, href)
				}
				if a := around(n); a != "" {
					ctx["around"] = a
				}
				a7s = append(a7s, Item{Check: CheckA7, PageURL: p.URL, Selector: sel, Text: name, Context: ctx})
			}
			return true
		})
	}
	for _, list := range [][]Item{a2s, a3s, a7s} {
		for _, it := range list {
			add(it)
		}
	}

	for _, lp := range []struct {
		check string
		kinds []lexicon.Kind
	}{
		{CheckR1, []lexicon.Kind{lexicon.LegalNotice}},
		{CheckR2, []lexicon.Kind{lexicon.Privacy}},
		{CheckR5, []lexicon.Kind{lexicon.Terms, lexicon.Withdrawal}},
	} {
		for _, k := range lp.kinds {
			l := legal.FindLinked(in, k)
			if !l.Loaded || l.Page.Empty {
				continue
			}
			text := cut(legal.ContentText(*l.Page), MaxPageChars)
			if text == "" {
				continue
			}
			add(Item{Check: lp.check, PageURL: l.Page.URL, Selector: "body", Text: text})
			break
		}
	}
	return items, beyond
}

func pageTitle(doc *html.Node) string {
	var t string
	domutil.Walk(doc, func(n *html.Node) bool {
		if t == "" && domutil.IsElement(n, "title") {
			t = collapse(domutil.Text(n))
		}
		return t == ""
	})
	return t
}

func ancestor(n *html.Node, tag string) *html.Node {
	for p := n.Parent; p != nil; p = p.Parent {
		if domutil.IsElement(p, tag) {
			return p
		}
	}
	return nil
}

func absolute(base, href string) string {
	b, err := url.Parse(base)
	if err != nil {
		return href
	}
	u, err := b.Parse(strings.TrimSpace(href))
	if err != nil {
		return href
	}
	return u.String()
}

var noField = map[string]bool{"hidden": true, "submit": true, "button": true, "image": true, "reset": true}

func fieldType(n *html.Node) string {
	if domutil.IsElement(n, "input") {
		t, _ := domutil.Attr(n, "type")
		if t = strings.ToLower(strings.TrimSpace(t)); t == "" {
			return "text"
		}
		return t
	}
	return n.Data
}

func isField(n *html.Node) bool {
	if domutil.IsElement(n, "select", "textarea") {
		return true
	}
	return domutil.IsElement(n, "input") && !noField[fieldType(n)]
}

// fieldLabel is the field's label text: aria-label, then <label for=id>, then a wrapping <label>.
func fieldLabel(doc, n *html.Node) string {
	if v, ok := domutil.Attr(n, "aria-label"); ok && collapse(v) != "" {
		return collapse(v)
	}
	if id, ok := domutil.Attr(n, "id"); ok && id != "" {
		var l string
		domutil.Walk(doc, func(c *html.Node) bool {
			if l == "" && domutil.IsElement(c, "label") {
				if f, _ := domutil.Attr(c, "for"); f == id {
					l = collapse(domutil.VisibleText(c))
				}
			}
			return l == ""
		})
		if l != "" {
			return l
		}
	}
	if lab := ancestor(n, "label"); lab != nil {
		return collapse(domutil.VisibleText(lab))
	}
	return ""
}

// formHeading is the first heading or legend inside the field's form or fieldset.
func formHeading(n *html.Node) string {
	box := ancestor(n, "fieldset")
	if box == nil {
		box = ancestor(n, "form")
	}
	if box == nil {
		return ""
	}
	var h string
	domutil.Walk(box, func(c *html.Node) bool {
		if h == "" && domutil.IsElement(c, "legend", "h1", "h2", "h3", "h4", "h5", "h6") {
			h = collapse(domutil.VisibleText(c))
		}
		return h == ""
	})
	return h
}

func isControl(n *html.Node) bool {
	if domutil.IsElement(n, "button") {
		return true
	}
	if domutil.IsElement(n, "a") {
		_, ok := domutil.Attr(n, "href")
		return ok
	}
	r, _ := domutil.Attr(n, "role")
	return strings.TrimSpace(r) == "button"
}

// controlName is aria-label, else the visible text, else the alt texts of images inside.
func controlName(n *html.Node) string {
	if v, ok := domutil.Attr(n, "aria-label"); ok && collapse(v) != "" {
		return collapse(v)
	}
	if t := collapse(domutil.VisibleText(n)); t != "" {
		return t
	}
	var alts []string
	domutil.Walk(n, func(c *html.Node) bool {
		if domutil.IsElement(c, "img") {
			if a, _ := domutil.Attr(c, "alt"); collapse(a) != "" {
				alts = append(alts, collapse(a))
			}
		}
		return true
	})
	return strings.Join(alts, " ")
}

func collapse(s string) string { return strings.Join(strings.Fields(s), " ") }

func cut(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n])
}

// maxAround is the length of the text around a control sent with AI-A7.
const maxAround = 200

// around is the visible text around a control (AI-A7 input): the nearest heading before it in its section, then the
// text of its parent, at most maxAround characters. The control's own name is not repeated.
func around(n *html.Node) string {
	var parts []string
	if h := nearestHeading(n); h != "" {
		parts = append(parts, h)
	}
	if n.Parent != nil {
		own := collapse(domutil.VisibleText(n))
		t := collapse(domutil.VisibleText(n.Parent))
		if own != "" {
			t = collapse(strings.Replace(t, own, " ", 1))
		}
		if t != "" {
			parts = append(parts, t)
		}
	}
	return cut(strings.Join(parts, " – "), maxAround)
}

// nearestHeading walks up the ancestors and returns the last heading before n inside the first ancestor that has one.
func nearestHeading(n *html.Node) string {
	for p := n.Parent; p != nil; p = p.Parent {
		var h string
		reached := false
		domutil.Walk(p, func(c *html.Node) bool {
			if reached {
				return false
			}
			if c == n {
				reached = true
				return false
			}
			if domutil.IsElement(c, "h1", "h2", "h3", "h4", "h5", "h6") {
				h = collapse(domutil.VisibleText(c))
				return false
			}
			return true
		})
		if h != "" {
			return h
		}
	}
	return ""
}

// openingTag renders the element's opening tag, e.g. <img src="/a.jpg" alt="Rote Mühle"> (AI-5c, RP-3a).
func openingTag(n *html.Node) string {
	var b strings.Builder
	b.WriteString("<" + n.Data)
	for _, a := range n.Attr {
		b.WriteString(" " + a.Key + `="` + html.EscapeString(a.Val) + `"`)
	}
	b.WriteString(">")
	return b.String()
}
