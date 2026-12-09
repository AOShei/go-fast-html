package blocks

import "github.com/go-fast-docs/go-fast-core"

// Act is a kind of active content, as input.active_content names it.
type Act uint8

const (
	ActScript   Act = iota // a script element that does not hold JSON: its text is stored
	ActHandler             // an event handler attribute (onclick): its code is stored
	ActAddress             // a link's javascript: or vbscript: address (a, area href)
	ActResource            // a javascript: or vbscript: address of a resource or form: stored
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
		{N: a[ActAddress], One: "address that runs a script (javascript:, vbscript:)", Many: "addresses that run a script (javascript:, vbscript:)"},
		{N: a[ActResource], One: "javascript: or vbscript: address of a resource or form", Many: "javascript: or vbscript: addresses of resources or forms", Stored: true},
		{N: a[ActFile], One: "script file", Many: "script files"},
	}
}
