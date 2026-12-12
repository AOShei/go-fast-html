package gofasthtml

import "testing"

// The label of a submit, button or reset input (its value) and the alt
// text of an image input are text of the element: a block made of it
// records the element's location.
func TestInputValueLocations(t *testing.T) {
	for _, c := range []struct{ src, text, at string }{
		{`<form><p>Email</p><input type="email" name="e"><input type="submit" value="Subscribe"></form><p>After</p>`,
			"Subscribe", `<input type="submit" value="Subscribe">`},
		{`<p>Name</p><input type="reset" value="Clear"><p>After</p>`, "Clear", `<input type="reset" value="Clear">`},
		{`<p>Name</p><input type=button value="Envoyer"><p>After</p>`, "Envoyer", `<input type=button value="Envoyer">`},
		{`<p>Name</p><input type="image" src="go.png" alt="Rechercher"><p>After</p>`, "Rechercher", `<input type="image" src="go.png" alt="Rechercher">`},
	} {
		doc := extract(t, c.src, nil)
		found := false
		for _, b := range doc.Parts[0].Blocks {
			if b.Text != c.text {
				continue
			}
			found = true
			if l := b.Loc; l.Length == 0 || c.src[l.Offset:l.Offset+l.Length] != c.at {
				t.Errorf("%s: loc %+v, want %q", c.text, l, c.at)
			}
		}
		if !found {
			t.Errorf("%s: no block in %s", c.text, show(doc))
		}
	}
}
