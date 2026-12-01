package fixes

import (
	"regexp"
	"strconv"
	"strings"
)

// Patches change the first opening tag of a snippet as written on the page (FX-1b "Nachher"). They work on the
// source text, so the rest of the snippet stays exactly as the user knows it. value may hold a {{placeholder}};
// it is inserted as is (callers escape page values with Attr).

// openTag returns the end index (exclusive, after '>') of the first start tag, or -1. Quotes are respected.
func openTag(s string) (start, end int) {
	start = strings.Index(s, "<")
	if start < 0 || start+1 >= len(s) || !isNameStart(s[start+1]) {
		return -1, -1
	}
	var q byte
	for i := start + 1; i < len(s); i++ {
		c := s[i]
		switch {
		case q != 0:
			if c == q {
				q = 0
			}
		case c == '"' || c == '\'':
			q = c
		case c == '>':
			return start, i + 1
		}
	}
	return -1, -1
}

func isNameStart(c byte) bool { return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' }

func attrRe(name string) *regexp.Regexp {
	return regexp.MustCompile(`(?is)(\s` + regexp.QuoteMeta(name) + `\s*=\s*)("[^"]*"|'[^']*'|[^\s>]+)`)
}

// SetAttr sets name="value" on the first tag: replaces an existing value or adds the attribute. "" if the
// snippet has no readable tag.
func SetAttr(snippet, name, value string) string {
	st, end := openTag(snippet)
	if st < 0 {
		return ""
	}
	tag := snippet[st:end]
	re := attrRe(name)
	if loc := re.FindStringSubmatchIndex(tag); loc != nil {
		tag = tag[:loc[4]] + `"` + value + `"` + tag[loc[5]:]
	} else if re2 := regexp.MustCompile(`(?is)\s` + regexp.QuoteMeta(name) + `(\s|/?>)`); re2.MatchString(tag) {
		// bare attribute (alt without value): give it the value
		loc := re2.FindStringSubmatchIndex(tag)
		tag = tag[:loc[0]] + " " + name + `="` + value + `"` + tag[loc[2]:]
	} else {
		cut := len(tag) - 1
		if strings.HasSuffix(tag, "/>") {
			cut = len(tag) - 2
			tag = strings.TrimRight(tag[:cut], " ") + " " + name + `="` + value + `" />`
			return snippet[:st] + tag + snippet[end:]
		}
		tag = tag[:cut] + " " + name + `="` + value + `"` + tag[cut:]
	}
	return snippet[:st] + tag + snippet[end:]
}

// RemoveAttr removes the attribute name (with or without value) from the first tag. "" if the snippet has no
// readable tag; the snippet unchanged if the tag lacks the attribute.
func RemoveAttr(snippet, name string) string {
	st, end := openTag(snippet)
	if st < 0 {
		return ""
	}
	tag := snippet[st:end]
	if loc := attrRe(name).FindStringIndex(tag); loc != nil {
		tag = tag[:loc[0]] + tag[loc[1]:]
	} else if re := regexp.MustCompile(`(?is)\s` + regexp.QuoteMeta(name) + `(\s|/?>)`); re.MatchString(tag) {
		loc := re.FindStringSubmatchIndex(tag)
		tag = tag[:loc[0]] + tag[loc[2]:]
	}
	return snippet[:st] + tag + snippet[end:]
}

// AddStyle appends "prop: value" to the style attribute of the first tag.
func AddStyle(snippet, prop, value string) string {
	st, end := openTag(snippet)
	if st < 0 {
		return ""
	}
	tag := snippet[st:end]
	decl := prop + ": " + value + ";"
	if m := attrRe("style").FindStringSubmatchIndex(tag); m != nil {
		old := strings.Trim(tag[m[4]:m[5]], `"'`)
		old = strings.TrimSpace(old)
		if old != "" && !strings.HasSuffix(old, ";") {
			old += ";"
		}
		if old != "" {
			old += " "
		}
		return snippet[:st] + tag[:m[4]] + `"` + old + decl + `"` + tag[m[5]:] + snippet[end:]
	}
	return SetAttr(snippet, "style", decl)
}

var headingTag = regexp.MustCompile(`(?i)^<h[1-6]\b`)

// RenameHeading changes the level of the first tag of a heading snippet (<h4 …> → <h3 …>). "" if it is no h1–h6.
func RenameHeading(snippet string, level int) string {
	st, _ := openTag(snippet)
	if st < 0 || !headingTag.MatchString(snippet[st:]) {
		return ""
	}
	out := snippet[:st] + "<h" + strconv.Itoa(level) + snippet[st+3:]
	// a closing tag in the snippet follows the new level too
	return regexp.MustCompile(`(?i)</h[1-6]>`).ReplaceAllString(out, "</h"+strconv.Itoa(level)+">")
}
