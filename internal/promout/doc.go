// Package promout writes the results of a scrape (internal/collect) as Prometheus text or OpenMetrics 1.0, in one of
// two ways: streamed into one HTTP reply (Output.Stream), or through a prometheus.Collector over a finished result
// set (Output.NewSnapshotCollector, for the static mode that serves cached snapshots). Label values and help texts go
// through the library's escaping; no exposition text is built by hand.
//
// # Naming sets
//
// A line carries a naming set (collect.Line.Names). New names come from the catalog: the Prometheus name derived from
// the OTLP definition, TYPE gauge or counter, UNIT (OpenMetrics only) taken from the name's unit word, and a HELP
// text built from the reply path, as the catalog holds no help text yet. Legacy names come from the legacy targets of
// the catalog (overrides/legacy.txt): the flattener gives such a sample its name, help, type and label names
// (flatten.Sample.Legacy) and this package writes them as given. A legacy counter goes through the library as today:
// the text format writes its name and TYPE counter as they are; OpenMetrics drops _total from the family and
// writes the sample with it, and writes a counter whose name has no _total as untyped. A line that asks for legacy
// names but that no target fits (collect.LegacyTargets) gets its new names, silently, and its new status series.
//
// # Status series
//
// New set, per line: solace_scrape_collector_success{collector}, solace_scrape_collector_duration_seconds{collector}
// and, on failure, solace_scrape_collector_error{collector,reason} (value 1); a line that a broker-level failure
// stopped before it was sent has its own series with that failure's reason. Legacy set: only today's
// solace_up{endpoint,error}: 1 with an empty error on success, 0 with an error text on failure. A broker-level
// failure (no 2xx reply: unreachable, timeout before the reply, auth, no_session, any status outside 2xx), which
// today's getters reported as up = -1, gives one endpoint="global" series with today's text, "HTTP status 404 (Not
// Found)" or the HTTP client's error (Post "<url>": ...), after which the remaining lines get no solace_up, as
// today. Failures after a reply read "unexpected result: <reason>" for a failed execute-result, as today, and a
// short fixed text per reason otherwise; the reply body never reaches a label, the log has the full error. The
// collector or endpoint label is the line's Label. A reply that mixes the sets carries each line's own.
//
// SnapshotCollector.Collect runs in a goroutine of Registry.Gather, so it recovers a panic and logs it.
//
// # Streaming
//
// Stream negotiates the format from Accept (text by default, OpenMetrics 1.0 when asked), then writes and flushes
// the families of each command as it finishes. A family that a still-running command can also produce (known from
// the catalog or the legacy targets before the commands run) is held until that command has finished, so that every
// family appears once. A series that two commands produce is written once, the command that finishes first
// winning, and counted (collect.Metrics.CrossCommandDuplicate; two legacy targets that give a series the same name and labels
// are counted the same way). The status series come last. The HTTP headers go out with the first write, so a reply whose
// every family is held starts when the last command it waits for has finished.
//
// The reply ends at the deadline: X-Prometheus-Scrape-Timeout-Seconds minus a safety margin, or the end of the
// request context, whichever is first. Commands that have not finished are reported as timeout. The HTTP status is
// 200 whenever Stream is called; the request handler (phase 6) answers 400 and 403 before it gets here.
package promout
