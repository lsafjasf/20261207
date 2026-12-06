// Package prefexplain embeds the deterministic local mock ranking fixture so
// the service, demo and tests behave identically regardless of the working
// directory. The program uses only the Go 1.24 standard library.
package prefexplain

import _ "embed"

// MockRankerJSON is the local mock candidate-ranking dataset: tenants,
// preference/memory rows, candidates and contribution rules.
//
//go:embed mock/ranker.json
var MockRankerJSON []byte
