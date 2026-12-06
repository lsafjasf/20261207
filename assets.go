package changenotes

import "embed"

// TestDataFS embeds the deterministic local fixtures (seed records and the
// local conflict mock) so the service and tests behave identically regardless
// of the process working directory.
//
//go:embed testdata/seed/*.json testdata/mock/*.json
var TestDataFS embed.FS

// ReadTestData returns the contents of an embedded testdata file, for example
// "testdata/seed/commits.json".
func ReadTestData(name string) ([]byte, error) {
	return TestDataFS.ReadFile(name)
}
