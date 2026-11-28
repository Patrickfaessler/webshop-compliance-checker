package fixes

import "testing"

// Spec: FX-1b — patches change only the first opening tag as written on the page.
func TestPatches(t *testing.T) {
	cases := []struct{ name, got, want string }{
		{"set new attr", SetAttr(`<img src="a.png" class="x">`, "alt", "Tee"), `<img src="a.png" class="x" alt="Tee">`},
		{"replace attr", SetAttr(`<img alt="" src="a.png">`, "alt", "Tee"), `<img alt="Tee" src="a.png">`},
		{"bare attr", SetAttr(`<img alt src="a.png">`, "alt", "Tee"), `<img alt="Tee" src="a.png">`},
		{"self closing", SetAttr(`<img src="a.png"/>`, "alt", "{{alt}}"), `<img src="a.png" alt="{{alt}}" />`},
		{"quote with >", SetAttr(`<a title="1 > 0" href="/">x</a>`, "lang", "de"), `<a title="1 > 0" href="/" lang="de">x</a>`},
		{"style new", AddStyle(`<p class="price">9 €</p>`, "color", "#595959"), `<p class="price" style="color: #595959;">9 €</p>`},
		{"style append", AddStyle(`<p style="font-weight:bold">x</p>`, "color", "red"), `<p style="font-weight:bold; color: red;">x</p>`},
		{"heading", RenameHeading(`<h4 class="t">Tee</h4>`, 3), `<h3 class="t">Tee</h3>`},
		{"remove attr", RemoveAttr(`<h1 class="t" aria-hidden="true">Tee</h1>`, "aria-hidden"), `<h1 class="t">Tee</h1>`},
		{"remove bare attr", RemoveAttr(`<input hidden name="q">`, "hidden"), `<input name="q">`},
		{"remove missing attr", RemoveAttr(`<h1>Tee</h1>`, "aria-hidden"), `<h1>Tee</h1>`},
		{"no tag", SetAttr(`Keine h1-Überschrift gefunden`, "alt", "x"), ``},
		{"not a heading", RenameHeading(`<p>x</p>`, 2), ``},
	}
	for _, c := range cases {
		if c.got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, c.got, c.want)
		}
	}
}
