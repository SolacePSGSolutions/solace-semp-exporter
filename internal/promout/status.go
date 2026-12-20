package promout

import (
	"errors"

	"solace_semp_exporter/internal/collect"
	"solace_semp_exporter/internal/semp"
)

// Names of the status series.
const (
	statusSuccess  = "solace_scrape_collector_success"
	statusDuration = "solace_scrape_collector_duration_seconds"
	statusError    = "solace_scrape_collector_error"
	legacyUp       = "solace_up"
	globalEndpoint = "global" // the endpoint label of a broker-level failure under the legacy set
)

var (
	collectorLabel = []string{"collector"}
	errorLabels    = []string{"collector", "reason"}
	upLabels       = []string{"endpoint", "error"}
)

// legacyTexts are the error labels of solace_up for failures after a reply, whose errors may quote the broker's
// reply; the log holds the full error.
var legacyTexts = map[string]string{
	collect.ReasonParse:       "the reply could not be read; see the log",
	collect.ReasonPageLimit:   "more reply pages than maxPages; see the log",
	collect.ReasonSeriesLimit: "more series than maxSeries; see the log",
	collect.ReasonTimeout:     "timeout while reading the reply; see the log",
}

// statusSamples returns the status series of the results, each line in its own set, in the order of results. legacy
// reports whether a line is written with legacy names.
func statusSamples(results []collect.Result, legacy func(collect.Line) bool) []Sample {
	var out []Sample
	globalDone := false
	for _, r := range results {
		label := r.Line.Label
		if legacy(r.Line) {
			if globalDone {
				continue // as today: a broker-level failure ends the status of the remaining lines
			}
			s, global := upSample(r)
			out = append(out, s)
			globalDone = global
			continue
		}
		success := 0.0
		if r.OK() {
			success = 1
		}
		out = append(out,
			Sample{Name: statusSuccess, Help: "Whether the show command succeeded (1) or failed (0).",
				LabelNames: collectorLabel, LabelValues: []string{label}, Value: success},
			Sample{Name: statusDuration, Help: "Seconds the show command took, replies and retries included.",
				Unit: "seconds", LabelNames: collectorLabel, LabelValues: []string{label}, Value: r.Duration.Seconds()})
		if !r.OK() {
			out = append(out, Sample{Name: statusError,
				Help:       "Set to 1 when the show command failed; the reason label says why (see the status reasons).",
				LabelNames: errorLabels, LabelValues: []string{label, r.Reason}, Value: 1})
		}
	}
	return out
}

// upSample is today's solace_up of one line: 1 with an empty error, or 0 with the error text of legacyError. A
// broker-level failure, which today's getters reported as up = -1, goes under endpoint "global" and global is true.
func upSample(r collect.Result) (s Sample, global bool) {
	s = Sample{Name: legacyUp, Help: "Was the last scrape of Solace broker successful.", LabelNames: upLabels,
		LabelValues: []string{r.Line.Label, ""}, Value: 1}
	if r.OK() {
		return s, false
	}
	s.Value = 0
	s.LabelValues[1], global = legacyError(r)
	if global {
		s.LabelValues[0] = globalEndpoint
	}
	return s, global
}

// legacyError returns the error label of a failed line's solace_up and whether the failure is broker-level: no 2xx
// reply (semp.BrokerError.BrokerLevel), also for a line that such a failure stopped before it was sent. A
// broker-level failure reads as today's postHTTP error: "HTTP status 404 (Not Found)", also for the 401 and 529 that
// brokerauth reports, or the HTTP client's error (Post "<url>": ...). A failed execute-result reads as today,
// "unexpected result: <reason>". Any other failure reads as a short fixed text per reason, never the error, which may
// quote the broker's reply; a failed result without an error reads as Unknown, as today.
func legacyError(r collect.Result) (string, bool) {
	if r.Err == nil {
		return "Unknown", false
	}
	var be *semp.BrokerError
	if errors.As(r.Err, &be) && be.BrokerLevel() {
		return be.Summary(), true
	}
	var rejected *collect.RejectedError
	if errors.As(r.Err, &rejected) {
		return "unexpected result: " + rejected.Result.Reason, false
	}
	if text, ok := legacyTexts[r.Reason]; ok {
		return text, false
	}
	return "failed (" + r.Reason + "); see the log", false
}
