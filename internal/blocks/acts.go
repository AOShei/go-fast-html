package blocks

import "github.com/go-fast-docs/go-fast-core"

// Act is a kind of active content, as input.active_content names it.
type Act uint8

const (
	ActScript   Act = iota // a script of a type a browser runs, code of it stored (inline, or in a data: address); JavaScript in a frame's, embed's or object's data: address
	ActHandler             // an event handler attribute (onclick): its code is stored
	ActAddress             // the javascript: or vbscript: address of a link with text (a, area href)
	ActResource            // any other javascript: or vbscript: address: its code is stored
	ActFile                // a script file of an EPUB or MHTML, not read
	NumActs
)

// Acts counts active content by kind.
type Acts [NumActs]int

// Add adds the counts of o.
func (a *Acts) Add(o *Acts) {
	for i, v := range o {
		a[i] += v
	}
}

// Items gives the kinds for gofastcore.ActiveContentMessage.
func (a *Acts) Items() []gofastcore.Active {
	return []gofastcore.Active{
		{N: a[ActScript], One: "script", Many: "scripts", Stored: true},
		{N: a[ActHandler], One: "event handler attribute", Many: "event handler attributes", Stored: true},
		{N: a[ActAddress], One: "link that runs a script (javascript:, vbscript:)", Many: "links that run a script (javascript:, vbscript:)"},
		{N: a[ActResource], One: "javascript: or vbscript: address", Many: "javascript: or vbscript: addresses", Stored: true},
		{N: a[ActFile], One: "script file", Many: "script files"},
	}
}
