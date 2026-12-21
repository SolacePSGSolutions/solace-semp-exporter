// Package flatten is the reply side of the SEMP v1 show engine: it turns one show command's reply pages into samples,
// guided by the generated catalog (internal/catalog). It never builds a tree of the reply; it streams the XML once.
//
//	plan, err := flatten.Compile(cmd, catalog.Software) // once per command and platform; safe to share
//	run := plan.NewRun(flatten.Options{MaxSeries: 10000}) // one per scrape of the command
//	page, err := run.Page(body, func(s flatten.Sample) { ... })
//	// page.Result: the execute-result; page.MoreCookie: for showcmd's Pager.Next, empty on the last page
//	stats := run.Stats()
//
// Compile fails when the command does not exist on the platform or the catalog is inconsistent (a label source that
// is no leaf of the tree or passes through a row, a sibling label below a row, a metric whose label list is not the
// labels of its node chain); both are systemic. A label source candidate the tree does not have is skipped, as long
// as one candidate is a leaf: a glob entry of labels.txt lists the candidates of every row it matches. A nil body or
// emit is a programming error and is not guarded.
//
// # Legacy plans
//
// legacy_golden_test.go freezes every legacy target's samples and skips over the golden replies in
// testdata/golden-legacy.
//
// Compile(cmd, p, flatten.WithLegacy(targets)) builds a plan that writes today's metrics instead of the catalog's:
// the definitions of the given legacy targets (catalog.LegacyTarget, from overrides/legacy.txt) are compiled against
// the same tree and run in the same single pass. A sample then carries Sample.Legacy, the name, help, kind and label
// names that the output writes, and Sample.Metric is nil. A definition reads its inputs (leaf texts, occurrence
// counts of an element, the position of a row) into slots of the frame of the nearest row above them. It is
// evaluated when the frame of its own row holds what it reads: early when every leaf has a value and it needs no
// count, else when the row ends; a definition that reads an enclosing row whose leaves are still missing waits at that
// row with a copy of its inputs, so the buffering stays one row of each level. The first text of a repeated element
// wins. An absent leaf emits nothing (a derive function over several leaves gets "" for the absent ones, and emits
// nothing only when all are absent); an absent leaf reads "" in a label or a filter. A value goes through parse, scale,
// div and round, in that order; a value that does not parse drops the sample and counts as a bad value, or reads 0
// with the bad=0 option. Series are keyed by legacy name and labels, so the duplicate rule, the series cap, the skip
// reports and the page repeats work as for new names; two targets that give a series the same name and labels keep
// the first. A tree deeper than 63 elements is refused for a legacy plan.
//
// # Envelope
//
// A page must be rpc-reply/rpc/show/<the command>, followed by execute-result. A different command element, a second
// rpc, show, command, more-cookie or execute-result, a missing execute-result, an ok reply without the command
// element, an empty or malformed document are errors with ReasonParse. A failed read of the body is not: Page returns
// the read error wrapped with %w, so the caller can tell a timeout (context.DeadlineExceeded) or a cut connection
// (io.ErrUnexpectedEOF) from a bad reply. A failed execute-result is not an error: Page.Result carries its code,
// reason and the text of parse-error, limit-error and permission-error, and the caller reports the command as
// rejected; every later page of the run fails with ReasonRejected. Unknown children of rpc-reply are skipped and
// counted like unknown data elements. Reading stops at the end of rpc-reply.
//
// # Values
//
// Number leaves take an XSD decimal, integer or double literal (and INF, -INF, NaN); boolean leaves true, false, 1,
// 0, yes and no in any case; uptime leaves are seconds: total-secs when the reply has it, otherwise days, hours, mins
// and secs, which must then all be present; a state-mapped text leaf the number of its exact text. An absent leaf
// emits nothing. A value that does not parse, a text longer than 4 KiB, a leaf with child elements, an uptime with a
// missing, repeated or invalid part, and a text the state mapping does not list skip that one sample and are counted
// (Stats.BadValues, Stats.UnknownStates); they never stop the page. An element the catalog does not know (newer
// firmware) is skipped with its subtree and counted once (Stats.UnknownElements); so is an unknown child of an
// uptime leaf. The catalog holds an uptime-type as one leaf; its parts days, hours, mins, secs and total-secs are
// read, not counted as unknown. Options.OnSkip receives every skip with its element path, for the log.
//
// # Labels and buffering
//
// Label values are resolved per row from the catalog's sources, the first candidate path with a non-empty text
// winning; a missing value is "". Const labels are known when their element opens; sibling labels take the text of
// the nearest preceding element of their name in the same parent, on this page or an earlier one of the run (a page
// may start with the rows of a VPN whose vpn-name came on the page before). Because a label's source may come after
// the metric leaves in document order (queue's info/message-vpn), a sample waits at the innermost open element whose
// label values are not final yet. An element's values become final when the best candidate of every label gave a
// value, or when the element ends. Samples are therefore buffered at most until the outermost row whose labels are
// still open ends: the bound is the samples of one row of the reply (for example one queue with its nested rows),
// never a whole page. Info series (one per row, value 1, its text leaves as labels) are emitted when their row ends.
//
// A label value longer than 4 KiB is never cut, as two cut values could make two series one: every sample of its row
// is dropped, counted (Stats.LongLabels) and reported.
//
// # Pages
//
// A series (metric and label values) is emitted once per run. A second sample of it on the same page is dropped and
// counted (Stats.DuplicateSeries); it signals a missing key label in the catalog. On a later page, a sample with the
// same value is dropped silently (Stats.PageRepeats): counts and limits outside the rows come on every page. One with
// another value is dropped too, keeping the first, and counted and reported (Stats.PageConflicts), so a per-page
// subtotal shows up in the log.
//
// # Series cap
//
// With Options.MaxSeries set, the run fails with ReasonSeriesLimit when one more distinct series would exceed it.
// Samples already handed to emit belong to an incomplete list: the caller must discard everything of the command and
// must never emit a truncated list. The same holds after any other error, and after a failed execute-result, as the
// samples emitted before it on that page or earlier ones are part of a list the broker did not finish.
//
// # Untrusted input
//
// The SEMP client skips TLS verification, so a reply is untrusted. Parsing never panics. A page is capped at
// Options.MaxPageBytes (DefaultMaxPageBytes, 8 MiB, when 0), the element nesting at 32, a more-cookie at 64 KiB as
// showcmd accepts it; each limit fails the page with ReasonParse. encoding/xml expands no entity other than the
// predefined ones and refuses a declared encoding other than UTF-8. Invalid UTF-8 and characters XML 1.0 forbids are
// replaced by U+FFFD while reading (Stats.ReplacedChars) instead of failing the page, so every label value is valid
// UTF-8, as client_golang requires; a character reference to a forbidden character still fails the page. The page
// cap counts the bytes after that replacement, which turns one invalid byte into three, so the decoder never sees
// more than the cap. Reply text in an error or a Skip.Path is quoted and cut to 1 KiB.
//
// Memory: encoding/xml holds every token whole, so the largest single token of a page bounds its buffer, which grows
// by doubling; a start element's attribute values are copied again as strings, and namespace declarations are kept
// until their element ends. A hostile page can thus make the decoder hold about three times the page cap (24 MiB at
// the default), however small its rows. Beyond that, a run holds the buffering above, each kept leaf text up to 4
// KiB, an uptime part up to 64 bytes, and, across pages, one entry of constant size (a 128-bit hash of the series, its
// value and page) per distinct series, bounded by MaxSeries when set.
package flatten
