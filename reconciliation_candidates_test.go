package tract

import (
	"math/big"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestTransactionMinor(t *testing.T) {
	for _, c := range []struct {
		precise   int64
		precision float64
		target    int
		want      string
	}{
		{15000, 100, 100, "15000"}, // 150.00 is 15000 cents, and not 150.
		{15025, 100, 100, "15025"},
		{150250, 1000, 100, "15025"},
		{15025, 100, 1000, "150250"},
		{150251, 1000, 100, ""}, // There is no such number of cents.
		{7, 0, 1, "7"},
	} {
		got, ok := transactionMinor(big.NewInt(c.precise), c.precision, c.target)
		if c.want == "" {
			assert.False(t, ok, "%+v became %v", c, got)
			continue
		}
		if assert.True(t, ok, "%+v", c) {
			assert.Equal(t, c.want, got.String(), "%+v", c)
		}
	}
}

func TestPlainReference(t *testing.T) {
	for _, c := range [][4]string{
		{"acct_a", "acct_a:1001", "", "1001"},
		{"acct_a", "acct_a:1001_q", "acct_a:1001", "1001"},
		{"acct_a", "ref_0b1", "acct_a:nota-88_q", "nota-88"}, // A reservation that went through the queue.
		{"acct_a", "txn_9_refund", "acct_a:1001", "1001"},
		{"acct_a", "acct_a:leva_q", "", "leva_q"}, // Somebody's own reference.
		{"default", "1001", "", "1001"},
		{"default", "acct_a:1001", "", "acct_a:1001"},
	} {
		assert.Equal(t, c[3], plainReference(c[0], c[1], c[2]), "%v", c)
	}
}
