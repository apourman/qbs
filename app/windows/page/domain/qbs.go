package domain

import "strings"

// Contract is the number of the agreement in contracts/app-address.md that the window knows.
const Contract = 1

// NoAddress is what is said when qbs, asked for an address, gave none and nothing else said why.
const NoAddress = "qbs gave no address."

// Answer is what qbs says when asked for an address, as that agreement describes.
type Answer struct {
	Contract int
	Address  string // lets one browser in, once
	Started  string // when that qbs started, which tells one run from the next
	Problem  string // why the address will not open here; "" when it will
}

// Page is what the window shows after a click. With neither an Address nor Says, the page
// stays as it is.
type Page struct {
	Started string // when the qbs of the page shown started; "" when none is shown
	Address string // to open
	Says    string // a sentence to show in place of a page
}

// Page returns what to show for the answer, when the window shows the page of the qbs that
// started at shown.
func (a Answer) Page(shown string) Page {
	switch {
	case a.Problem != "":
		return Page{Says: a.Problem}
	case a.Contract != Contract:
		return Page{Says: "This window does not know how that qbs answers. Run qbs app --icon again."}
	// Only a web address is opened: the usual browser would start a program by its path.
	case !strings.HasPrefix(a.Address, "http://") && !strings.HasPrefix(a.Address, "https://"):
		return Page{Says: NoAddress}
	case a.Started != "" && a.Started == shown:
		return Page{Started: shown}
	}
	return Page{Started: a.Started, Address: a.Address}
}

// Qbs is the qbs at a place.
type Qbs interface {
	// Ask asks for a way into the page. It starts qbs when none runs for the place's folder.
	// An error says why there is none, in the words of qbs or WSL where they said so.
	Ask(Place) (Answer, error)
}
