package main

// Offline license tooling. A self-hosted commercial license is a signed token
// the operator issues to a customer and the customer's deployment verifies
// without calling home. Like `tract reconcile` and `tract dsl`, these commands
// do not load tract.json or touch the database.

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/miguellzzz72-source/tract/billing"
	"github.com/spf13/cobra"
)

func licenseCommands() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "license",
		Short: "Issue and verify offline Tract licenses",
		PersistentPreRunE: func(*cobra.Command, []string) error {
			return nil
		},
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	cmd.AddCommand(licenseKeygenCommand(), licenseIssueCommand(), licenseVerifyCommand())
	return cmd
}

func licenseKeygenCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "keygen",
		Short: "Generate an Ed25519 key pair for signing licenses",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			pub, priv, err := billing.GenerateKeyPair()
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			_, _ = fmt.Fprintf(out, "public_key=%s\n", billing.EncodeKey(pub))
			_, _ = fmt.Fprintf(out, "private_key=%s\n", billing.EncodeKey(priv))
			return nil
		},
	}
}

func licenseIssueCommand() *cobra.Command {
	var (
		privateKeyHex string
		owner         string
		planID        string
		days          int
		includedLines int64
		overageCents  int64
		licenseID     string
		features      []string
	)
	cmd := &cobra.Command{
		Use:   "issue",
		Short: "Sign a license token for an owner and plan",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if strings.TrimSpace(privateKeyHex) == "" {
				privateKeyHex = os.Getenv("TRACT_LICENSE_PRIVATE_KEY")
			}
			if strings.TrimSpace(privateKeyHex) == "" {
				return errors.New("a signing key is required: pass --private-key or set TRACT_LICENSE_PRIVATE_KEY")
			}
			priv, err := billing.ParsePrivateKey(privateKeyHex)
			if err != nil {
				return err
			}
			plan, ok := billing.PlanByID(strings.ToLower(strings.TrimSpace(planID)))
			if !ok {
				return fmt.Errorf("unknown plan %q (use free, starter, pro or enterprise)", planID)
			}
			if days <= 0 {
				return errors.New("--days must be positive")
			}
			if includedLines < 0 {
				includedLines = plan.IncludedLines
				if plan.Unlimited {
					includedLines = -1
				}
			}
			if !cmd.Flags().Changed("overage-cents") {
				overageCents = plan.OveragePerLineCents
			}
			if len(features) == 0 {
				features = []string{"reconciliation"}
			}
			now := time.Now().UTC()
			claims := billing.LicenseClaims{
				LicenseID:           firstNonEmpty(licenseID, billing.NewLicenseID()),
				OwnerID:             strings.TrimSpace(owner),
				PlanID:              plan.ID,
				PlanName:            plan.Name,
				Features:            features,
				IncludedLines:       includedLines,
				OveragePerLineCents: overageCents,
				IssuedAt:            now,
				ExpiresAt:           now.AddDate(0, 0, days),
			}
			token, err := billing.SignLicense(priv, claims)
			if err != nil {
				return err
			}
			_, _ = fmt.Fprintln(cmd.OutOrStdout(), token)
			return nil
		},
	}
	f := cmd.Flags()
	f.StringVar(&privateKeyHex, "private-key", "", "Signing private key (hex); defaults to TRACT_LICENSE_PRIVATE_KEY")
	f.StringVar(&owner, "owner", "", "Customer / account identifier (required)")
	f.StringVar(&planID, "plan", billing.PlanPro, "Plan: free, starter, pro or enterprise")
	f.IntVar(&days, "days", 365, "Validity in days from now")
	f.Int64Var(&includedLines, "included-lines", -1, "Monthly included lines (-1 = plan default, 0 = unlimited)")
	f.Int64Var(&overageCents, "overage-cents", 0, "Overage price per line in cents (defaults to the plan's)")
	f.StringVar(&licenseID, "license-id", "", "License identifier (defaults to a random one)")
	f.StringSliceVar(&features, "feature", nil, "Feature flags embedded in the license")
	return cmd
}

func licenseVerifyCommand() *cobra.Command {
	var (
		token        string
		tokenFile    string
		publicKeyHex string
	)
	cmd := &cobra.Command{
		Use:   "verify",
		Short: "Verify a license token offline",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if strings.TrimSpace(publicKeyHex) == "" {
				publicKeyHex = os.Getenv("TRACT_LICENSE_PUBLIC_KEY")
			}
			if strings.TrimSpace(publicKeyHex) == "" {
				return errors.New("a verification key is required: pass --public-key or set TRACT_LICENSE_PUBLIC_KEY")
			}
			pub, err := billing.ParsePublicKey(publicKeyHex)
			if err != nil {
				return err
			}
			if tokenFile != "" {
				raw, err := os.ReadFile(tokenFile)
				if err != nil {
					return fmt.Errorf("read token file: %w", err)
				}
				token = string(raw)
			}
			token = strings.TrimSpace(token)
			if token == "" {
				return errors.New("a license token is required: pass --token or --token-file")
			}
			claims, err := billing.VerifyLicense(pub, token, time.Now().UTC())
			if err != nil {
				return err
			}
			out, err := json.MarshalIndent(claims, "", "  ")
			if err != nil {
				return err
			}
			_, _ = fmt.Fprintln(cmd.OutOrStdout(), string(out))
			return nil
		},
	}
	f := cmd.Flags()
	f.StringVar(&token, "token", "", "License token")
	f.StringVar(&tokenFile, "token-file", "", "File containing the license token")
	f.StringVar(&publicKeyHex, "public-key", "", "Verification public key (hex); defaults to TRACT_LICENSE_PUBLIC_KEY")
	return cmd
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}
