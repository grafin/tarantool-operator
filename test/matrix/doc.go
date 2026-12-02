// Package matrix is the root of the multi-product Helm+kube data-matrix suite.
// Product harness: test/matrix/harness. Per-product tests: test/matrix/tdb|tqe|tcs.
// Tests live behind //go:build matrix — not compiled in CI / `go test ./...`.
// Run manually: make e2e-matrix
package matrix
