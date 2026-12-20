package showcmd

import (
	"net/url"
	"sort"
	"strings"
)

// Query parameters that select what a request scrapes.
const (
	ShowParam   = "show" // show=<show value>, repeatable
	AliasPrefix = "m."   // m.<Name>=<vpn>|<item>, repeatable
)

// Kind is the kind of input a scrape request carries.
type Kind int

// Request kinds. A request carries exactly one kind.
const (
	KindNone  Kind = iota // no show= and no m. lines: a module path, or nothing to scrape
	KindShow              // show= lines
	KindAlias             // m.<Name>= lines
)

func (k Kind) String() string {
	switch k {
	case KindShow:
		return "show"
	case KindAlias:
		return "alias"
	}
	return "none"
}

// Classify returns the kind of a request's query parameters: show= lines, m. lines, or neither. A request that mixes
// show= and m. lines is refused with ErrInvalid. Every other parameter (broker address, credentials, isHWBroker, ...)
// is not a request kind and is ignored here.
func Classify(query url.Values) (Kind, error) {
	var aliases []string
	for key := range query {
		if strings.HasPrefix(key, AliasPrefix) {
			aliases = append(aliases, key)
		}
	}
	_, show := query[ShowParam]
	switch {
	case show && len(aliases) > 0:
		sort.Strings(aliases)
		return KindNone, invalidf("", "", "", "a request uses show= lines or m. lines, not both (show= and %s)",
			quoteText(aliases[0]))
	case show:
		return KindShow, nil
	case len(aliases) > 0:
		return KindAlias, nil
	}
	return KindNone, nil
}
