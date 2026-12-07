/*
Copyright 2024 Tract Finance Authors.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

	http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package tract

import (
	"context"
	"fmt"
	"math"
	"math/big"
	"time"

	"github.com/miguellzzz72-source/tract/reconciliation"
)

// candidatePageSize is the read size while draining the ledger side.
const candidatePageSize = 1000

// ReconciliationCandidates returns the ledger transactions a reconciliation pass
// may pair with, with every amount expressed in minor units at targetPrecision.
//
// The conversion is the reason this function exists. Tract stores
// precise_amount as amount × precision, while an external record's amount is
// minor units at the source's precision. The two are not the same scale, and
// comparing them directly is a silent factor-of-a-hundred error: a 100.00
// statement line would never match its own 100.00 ledger entry, and would
// happily match a 1.00 one instead.
//
// A transaction whose amount cannot be represented exactly at the target
// precision is skipped rather than rounded: the matcher's job is to compare
// money, and inventing a digit would defeat it.
func (s *Tract) ReconciliationCandidates(ctx context.Context, currency string, targetPrecision int, from, to time.Time) ([]*reconciliation.Candidate, error) {
	var (
		out []*reconciliation.Candidate
		cur *string
	)
	if currency != "" {
		cur = &currency
	}

	for offset := int64(0); ; offset += candidatePageSize {
		txns, err := s.datasource.GetTransactionsByCriteria(ctx, nil, nil, cur, &from, &to, candidatePageSize, offset)
		if err != nil {
			return nil, fmt.Errorf("load ledger transactions: %w", err)
		}

		for _, txn := range txns {
			minor, ok := transactionMinor(txn.PreciseAmount, txn.Precision, targetPrecision)
			if !ok {
				continue
			}
			out = append(out, &reconciliation.Candidate{
				ID:          txn.TransactionID,
				Amount:      minor,
				Currency:    txn.Currency,
				OccurredAt:  txn.CreatedAt,
				Reference:   txn.Reference,
				Description: txn.Description,
			})
		}

		if len(txns) < candidatePageSize {
			break
		}
	}

	return out, nil
}

// transactionMinor converts a stored transaction amount into minor units at
// targetPrecision.
//
// Two steps, because Tract's representation carries the precision twice:
// precise_amount is the amount scaled by its own precision, so dividing by that
// precision gives the amount in minor units, which is then rescaled to the
// target.
func transactionMinor(precise *big.Int, precision float64, targetPrecision int) (*big.Int, bool) {
	if precise == nil {
		return nil, false
	}
	if targetPrecision <= 0 {
		targetPrecision = 100
	}

	own := int64(math.Round(precision))
	if own <= 0 {
		own = 1
	}
	if own > math.MaxInt32 {
		return nil, false
	}

	// amount (minor units at `own`) = precise_amount / own
	minor, remainder := new(big.Int).QuoRem(precise, big.NewInt(own), new(big.Int))
	if remainder.Sign() != 0 {
		// The stored amount is finer than its own declared precision. Refusing
		// it is better than truncating a digit the ledger actually holds.
		return nil, false
	}

	return reconciliation.NormalizeMinor(minor, int(own), targetPrecision)
}
