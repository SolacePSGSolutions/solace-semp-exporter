package collect

import (
	"fmt"
	"time"

	"solace_semp_exporter/internal/catalog"
	"solace_semp_exporter/internal/flatten"
	"solace_semp_exporter/internal/semp"
	"solace_semp_exporter/internal/showcmd"
)

// MaxParallel is the most commands of one scrape that run at the same time against a broker.
const MaxParallel = 3

// Status reasons of a failed command, the values of the reason label of solace_scrape_collector_error.
const (
	ReasonUnreachable = semp.ReasonUnreachable    // the broker could not be reached
	ReasonTimeout     = semp.ReasonTimeout        // request timeout, scrape deadline or cancel
	ReasonAuth        = semp.ReasonAuth           // HTTP 401, or a login the broker refused
	ReasonNoSession   = semp.ReasonNoSession      // HTTP 529: no free SEMP session
	ReasonHTTP        = semp.ReasonHTTP           // an HTTP status outside 2xx other than 401 and 529
	ReasonRejected    = flatten.ReasonRejected    // the broker failed the command (execute-result)
	ReasonParse       = flatten.ReasonParse       // the reply is not a valid reply of the command
	ReasonPageLimit   = showcmd.ReasonPageLimit   // maxPages reached, or a repeated more-cookie
	ReasonSeriesLimit = flatten.ReasonSeriesLimit // more series than maxSeries

	// ReasonUnclassified is the reason of an error that carries no reason and no context error. It is parse: the
	// reply or the command could not be processed, and the log has the error.
	ReasonUnclassified = ReasonParse
)

// Reasons lists every reason a failed Result can carry.
var Reasons = []string{ReasonUnreachable, ReasonTimeout, ReasonAuth, ReasonNoSession, ReasonHTTP, ReasonRejected,
	ReasonParse, ReasonPageLimit, ReasonSeriesLimit}

// NameSet is the set of metric names a command's samples are written with.
type NameSet int

// Naming sets: the names of the catalog, or today's names of the legacy getters (legacy.txt).
const (
	NamesNew NameSet = iota
	NamesLegacy
)

func (n NameSet) String() string {
	if n == NamesLegacy {
		return "legacy"
	}
	return "new"
}

// Line is one command of a scrape.
type Line struct {
	Request *showcmd.Request
	// Label names the command in the status series: the canonical show value of a show= line, the alias name of an
	// m. line.
	Label string
	Names NameSet
	// Alias is the name of an m.<Name> line, empty for a show= line. With legacy names an m. line runs exactly the
	// legacy target of that name; a show= line runs every legacy target of its form and platform.
	Alias string
}

// LegacyTargets returns the legacy targets that write line's samples, or nil when the line has new names: it asks
// for them but no target fits its form and platform, or its command is not in cat. The result is a subset of the
// catalog's targets, so request input can never create one.
func LegacyTargets(cat *catalog.Catalog, l Line) []*catalog.LegacyTarget {
	if l.Names != NamesLegacy {
		return nil
	}
	cmd, ok := cat.Command(l.Request.Command())
	if !ok {
		return nil
	}
	return cmd.LegacyTargetsFor(l.Alias, l.Request.Form(), l.Request.Platform())
}

// Options are the limits of a scrape.
type Options struct {
	PageSize  int // num-elements of every request; at least 1
	MaxPages  int // most pages one command may read; 0 means no cap
	MaxSeries int // most series one command may produce; 0 means no cap
}

func (o Options) validate() error {
	switch {
	case o.PageSize < 1:
		return fmt.Errorf("collect: page size %d: it must be at least 1 (sempPageSize)", o.PageSize)
	case o.MaxPages < 0:
		return fmt.Errorf("collect: maxPages %d: use 0 for no cap or a positive value", o.MaxPages)
	case o.MaxSeries < 0:
		return fmt.Errorf("collect: maxSeries %d: use 0 for no cap or a positive value", o.MaxSeries)
	}
	return nil
}

// Result is the outcome of one command.
type Result struct {
	Index    int // position of the line in the scrape
	Line     Line
	Samples  []flatten.Sample // all samples of the command; nil when it failed
	Reason   string           // empty on success, otherwise one of Reasons
	Err      error            // the failure, for the log and the legacy status text; nil on success
	Duration time.Duration
}

// OK reports whether the command succeeded.
func (r Result) OK() bool {
	return r.Reason == ""
}
