

package search

import (
	"errors"
	"fmt"
	"strings"
)

const typesenseOutOfMemoryCode = "OUT_OF_MEMORY"

// ErrMemoryBackpressure marks an indexing task that Typesense rejected at its
// native memory limit. Workers use this sentinel to retry without consuming
// their normal failure budget.
var ErrMemoryBackpressure = errors.New("typesense memory backpressure")

// IsMemoryBackpressure reports whether Typesense rejected a write because its
// native memory-used-max-percentage limit was reached.
func IsMemoryBackpressure(err error) bool {
	if err == nil {
		return false
	}
	return errors.Is(err, ErrMemoryBackpressure) ||
		strings.Contains(strings.ToUpper(err.Error()), typesenseOutOfMemoryCode)
}

// MarkMemoryBackpressure wraps a native Typesense rejection with the sentinel
// used by the index worker's retry policy.
func MarkMemoryBackpressure(err error) error {
	if !IsMemoryBackpressure(err) || errors.Is(err, ErrMemoryBackpressure) {
		return err
	}
	return fmt.Errorf("%w: %w", ErrMemoryBackpressure, err)
}
