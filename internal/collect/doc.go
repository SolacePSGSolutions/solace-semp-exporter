// Package collect runs one scrape against one broker: a list of resolved show requests goes through the SEMP
// transport (internal/semp), the flattener (internal/flatten) and comes out as one Result per command.
//
//	plans := collect.NewPlanCache(cat)                 // once; plans are immutable and shared
//	metrics := collect.NewMetrics()                    // once; register it as a prometheus.Collector
//	c, err := collect.New(logger, plans, metrics)      // once
//	err = c.Run(ctx, client, lines, collect.Options{PageSize: 100}, func(r collect.Result) { ... })
//
// # Naming sets and legacy targets
//
// A line carries a naming set. A line with legacy names (Line.Names == NamesLegacy) runs the legacy targets that fit it
// (LegacyTargets): an m.<Name> line (Line.Alias set) runs exactly the target of that name, or of the name without a
// V1 suffix, when the target's form (Request.Form: the command and keywords, no parameters) and platform fit; a show=
// line runs every target whose form and platform fit, in file order, in one plan. No fitting target means new names,
// silently. The plan cache is keyed by command, platform and the joined target names; the targets are checked to be
// the catalog's own, so request input never adds an entry: at most commands x platforms x the catalog's target sets.
//
// # Results
//
// Run delivers exactly one Result per line, each as soon as its command has finished, so an output can write early.
// The deliver callback is never called concurrently. A command either succeeds and delivers all of its samples, or
// it fails and delivers none: a truncated list is never emitted, also when page 2 or a later page fails. A failure
// has exactly one reason of Reasons and the error that caused it; the error goes to the log (command, reason, error;
// the commands a broker-level failure stopped are logged once, see below) and never into a label.
//
// # Reasons
//
// The reason is read with errors.As from the first error of the chain that has a Reason() string method (a
// *semp.BrokerError, a *flatten.Error, a *showcmd.PageLimitError, or the rejection of a failed execute-result). A
// reason that is not in Reasons is not trusted. An error without a usable reason is a timeout when it carries a
// context deadline or a cancel, and ReasonUnclassified otherwise, so the status series never shows a value outside
// the contract; the log still holds the error.
//
// # Broker-level failures
//
// Commands are started in line order, at most MaxParallel at a time. A failure before a reply body was read (no 2xx
// response: the broker is unreachable, does not answer in time, refuses the login, has no free SEMP session or
// answers another status; semp.BrokerError.BrokerLevel) would repeat on every command, so it closes the scrape's
// semp.Latch: every request of the scrape that has not been sent yet, also one waiting for a connection slot or a
// later page, fails unsent with the same reason (unreachable, timeout, auth, no_session or http) and a
// *semp.NotSentError that unwraps to that failure. With one connection per broker (the default) the broker sees
// exactly one failed request per scrape, as with today's sequential getters. A command whose request is on the wire
// is left to finish. The failure is logged with its command; the commands not sent are logged once per scrape, with
// their count. A failure while reading a reply body (a timeout, a cut connection) is not broker-level and fails only
// its command: timeout, or parse for a body it could not read. When the context ends, commands that have not started
// fail with timeout.
//
// Run never panics: a panic inside a command fails that command (ReasonUnclassified), and a panic of deliver is
// logged and leaves the other commands running.
//
// # Self-metrics
//
// Metrics counts what the flattener skipped, per show command (never per show value: that is request input and would
// have unbounded cardinality). Single skips go to the log at debug level.
package collect
