

package main

import (
	"context"
	"fmt"

	"github.com/sirupsen/logrus"
	"github.com/spf13/cobra"
)

// verifyChainCommands replays the transaction hash chain from genesis and
// reports whether history is intact. Exits non-zero on the first broken link.
func verifyChainCommands(b *tractInstance) *cobra.Command {
	return &cobra.Command{
		Use:           "verify-chain",
		Short:         "Replay and verify the transaction hash chain from genesis",
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			result, err := b.tract.VerifyChain(context.Background(), nil)
			if err != nil {
				return fmt.Errorf("verify-chain failed: %w", err)
			}
			if !result.Verified {
				return fmt.Errorf("chain BROKEN at seq %d (txn %s): %s",
					result.BrokenSeq, result.BrokenTxnID, result.Reason)
			}
			logrus.Infof("chain verified: %d transactions sealed, head %s at seq %d",
				result.LastSeq, result.HeadHash, result.LastSeq)
			return nil
		},
	}
}
