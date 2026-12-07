

package search

import (
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestIsMemoryBackpressure(t *testing.T) {
	t.Run("recognizes wrapped native response", func(t *testing.T) {
		err := fmt.Errorf(
			"failed to upsert document in Typesense: %w",
			errors.New(`status: 422 response: {"message":"Rejecting write: running out of resource type: OUT_OF_MEMORY"}`),
		)
		assert.True(t, IsMemoryBackpressure(err))
		marked := MarkMemoryBackpressure(err)
		assert.ErrorIs(t, marked, ErrMemoryBackpressure)
		assert.True(t, IsMemoryBackpressure(marked))
	})

	t.Run("is case insensitive", func(t *testing.T) {
		assert.True(t, IsMemoryBackpressure(errors.New("resource type: out_of_memory")))
	})

	t.Run("does not classify other failures", func(t *testing.T) {
		assert.False(t, IsMemoryBackpressure(errors.New("connection refused")))
		assert.False(t, IsMemoryBackpressure(errors.New("OUT_OF_DISK")))
		assert.False(t, IsMemoryBackpressure(nil))
	})

	t.Run("does not mark unrelated errors", func(t *testing.T) {
		err := errors.New("connection refused")
		assert.Same(t, err, MarkMemoryBackpressure(err))
	})
}
