package blocks

import (
	"strings"

	"github.com/go-fast-docs/go-fast-core"
)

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

// inlineNames are each kind's name, for one and for more than one, as
// input.unread_content names a resource given in a data: address and not
// read.
var inlineNames = [NumRefs][2]string{
	RefPicture:    {"picture in a data: address", "pictures in data: addresses"},
	RefObject:     {"object in a data: address", "objects in data: addresses"},
	RefPlugin:     {"plug-in in a data: address", "plug-ins in data: addresses"},
	RefFrame:      {"frame in a data: address", "frames in data: addresses"},
	RefStylesheet: {"stylesheet in a data: address", "stylesheets in data: addresses"},
	RefScript:     {"script in a data: address", "scripts in data: addresses"},
	RefMedia:      {"media file in a data: address", "media files in data: addresses"},
	RefForm:       {"form target in a data: address", "form targets in data: addresses"},
	RefResource:   {"linked resource in a data: address", "linked resources in data: addresses"},
	RefReload:     {"address to reload from in a data: address", "addresses to reload from in data: addresses"},
}

// Unread gives the kinds counted, as resources given in data: addresses
// and not read, for gofastcore.UnreadContentMessage.
func (r *Refs) Unread() []gofastcore.Unread {
	out := make([]gofastcore.Unread, 0, NumRefs)
	for k, n := range r {
		out = append(out, gofastcore.Unread{N: n, One: inlineNames[k][0], Many: inlineNames[k][1]})
	}
	return out
}
