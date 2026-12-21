// Package parity holds the parity harness between today's hand-written SEMP v1 getters and the catalog engine.
//
// It is test only: everything but this comment lives in _test.go files, and the package is removed together with the
// getters in phase 6 of the rebuild. Its tests run each of today's 49 scrape targets against fake broker replies,
// record the series the getters emit (name, help, type, labels, value) and, with PARITY_DRAFT=1, draft the legacy
// metric mapping (testdata/legacy.draft.txt) by placing every value and label on a leaf of the reply, listing what
// it cannot place in testdata/unplaced.txt. compare_test.go compares the legacy names of the engine with the getters
// on every reply (exception table with a reason per difference) and checks that legacy.txt covers every family.
package parity
