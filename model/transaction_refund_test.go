

package model

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestRefundReference(t *testing.T) {
	const original = "txn_abc123"
	assert.Equal(t, "txn_abc123_refund", RefundReference(original))
	assert.Equal(t, original+RefundReferenceSuffix, RefundReference(original))
}
