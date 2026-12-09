package blocks

import "github.com/go-fast-docs/go-fast-core"

// Act is a kind of active content, as input.active_content names it.
type Act uint8

const (
	ActScript  Act = iota // a script element in JavaScript or VBScript: its text is stored
	ActHandler            // an event handler attribute (onclick)
	ActAddress            // a javascript: or vbscript: address
	ActFile               // a script file of an EPUB or MHTML, not read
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
		{N: a[ActHandler], One: "event handler attribute", Many: "event handler attributes"},
		{N: a[ActAddress], One: "address that runs a script (javascript:, vbscript:)", Many: "addresses that run a script (javascript:, vbscript:)"},
		{N: a[ActFile], One: "script file", Many: "script files"},
	}
}
