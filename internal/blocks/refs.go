package blocks

import "strings"

// Ref is a kind of reference to a file or address outside the document,
// as the message of input.external_reference names it. The names are
// those go-fast-odf gives the same things.
type Ref uint8

const (
	RefPicture    Ref = iota // img, an SVG image, input type=image
	RefObject                // object
	RefPlugin                // embed
	RefFrame                 // iframe, frame
	RefStylesheet            // link rel=stylesheet
	RefScript                // script src
	RefMedia                 // audio, video, source, track, bgsound
	RefForm                  // a form's action
	RefResource              // any other link element that loads, a src elsewhere
	RefReload                // meta http-equiv=refresh with an address
	NumRefs
)

// refNames are each kind's name, for one and for more than one, in the
// order a message lists them.
var refNames = [NumRefs][2]string{
	RefPicture:    {"a linked picture", "linked pictures"},
	RefObject:     {"a linked object", "linked objects"},
	RefPlugin:     {"a plug-in", "plug-ins"},
	RefFrame:      {"a frame", "frames"},
	RefStylesheet: {"a stylesheet", "stylesheets"},
	RefScript:     {"a script", "scripts"},
	RefMedia:      {"a media file", "media files"},
	RefForm:       {"a form target", "form targets"},
	RefResource:   {"a linked resource", "linked resources"},
	RefReload:     {"an address to reload from", "addresses to reload from"},
}

// Refs counts references outside the document by kind.
type Refs [NumRefs]int

// Total is the number of references of every kind.
func (r *Refs) Total() int {
	n := 0
	for _, v := range r {
		n += v
	}
	return n
}

// Add adds the counts of o.
func (r *Refs) Add(o *Refs) {
	for i, v := range o {
		r[i] += v
	}
}

// Detail names the kinds counted, for gofastcore.ExternalReferenceMessage:
// "linked pictures, a stylesheet".
func (r *Refs) Detail() string {
	var parts []string
	for i, v := range r {
		switch {
		case v == 1:
			parts = append(parts, refNames[i][0])
		case v > 1:
			parts = append(parts, refNames[i][1])
		}
	}
	return strings.Join(parts, ", ")
}
