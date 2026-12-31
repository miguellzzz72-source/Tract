package model

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestNamesOfAnAccount(t *testing.T) {
	assert.Equal(t, "acct_a:1001", OwnReference("acct_a", "1001"))
	assert.Equal(t, "acct_a", ReferenceOwner("acct_a:1001"))
	assert.Equal(t, "@acct_a:caixa", OwnIndicator("acct_a", "@caixa"))
	assert.Equal(t, "acct_a", IndicatorOwner("@acct_a:caixa"))
	assert.Equal(t, "bln_1", OwnIndicator("acct_a", "bln_1"), "only a name is somebody's")
	assert.Equal(t, "acct_a", LedgerOwner(NewLedgerID("acct_a")))
	assert.Equal(t, "acct_a", LedgerOwner(GeneralLedgerOf("acct_a")))

	// The operator's stay as they always were.
	for _, owner := range []string{"", DefaultOwner} {
		assert.Equal(t, "1001", OwnReference(owner, "1001"))
		assert.Equal(t, "@World", OwnIndicator(owner, "@World"))
		assert.Empty(t, LedgerOwner(NewLedgerID(owner)))
	}
	for _, name := range []string{"", "1001", "acct_a", "x:acct_a:1", "general_ledger_id", "@World"} {
		assert.Empty(t, ReferenceOwner(name)+IndicatorOwner(name)+LedgerOwner(name), name)
	}
	assert.True(t, IsGeneratedReference("ref_1") && IsGeneratedReference(RefundReference("txn_1")))
	assert.False(t, IsGeneratedReference("txn_1") || IsGeneratedReference("1001"))
}
