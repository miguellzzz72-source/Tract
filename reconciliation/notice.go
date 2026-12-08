/*
Copyright 2024 Tract Finance Authors.
Copyright 2024-2026 Tract Finance Authors.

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

package reconciliation

// Telling somebody a reconciliation happened.
//
// A scheduled run that ends in silence is only half a product: the client has to
// open a screen to find out whether anything is wrong, which means in practice
// that nobody looks until a month-end panic. The notice is the other half — the
// answer arriving where the person already is.
//
// The split here is deliberate. This file decides *what* is worth telling and in
// what shape; it does not decide how it travels. Delivery is an interface with no
// implementation in this package, because the module has no business knowing
// whether the answer goes by webhook, Slack or e-mail, and because a test that
// had to stand up an SMTP server to check a sentence would not get written.

import (
	"context"
	"fmt"
	"math/big"
	"sort"
	"strings"
	"time"
)

// Notifier delivers a notice.
//
// It is called once per source that produced a run. Returning an error does not
// undo the reconciliation: the numbers are already stored and a failed e-mail is
// not a failed close.
type Notifier interface {
	Notify(ctx context.Context, n *Notice) error
}

// maxNoticeFindings bounds the list inside a notice.
//
// A reconciliation with 400 open findings is a real outcome — a broken import, a
// ledger that stopped syncing — and mailing 400 paragraphs helps nobody. The count
// is always complete; the list is a sample that names the worst ones, and the API
// has the rest.
const maxNoticeFindings = 20

// NoticeFinding is one thing that needs investigating, in the words the panel
// would use.
type NoticeFinding struct {
	ExceptionID string `json:"exception_id"`
	Kind        string `json:"kind"`
	Severity    string `json:"severity"`
	Amount      string `json:"amount"`
	Explanation string `json:"explanation"`
	Suggestion  string `json:"suggestion"`
}

// Notice is what one scheduled reconciliation has to say.
//
// The numbers are the ones the run already carries; nothing here is recomputed.
// A notice that disagreed with the run would be worse than no notice, because the
// person reading it has no way to tell which one is right.
type Notice struct {
	SourceID   string `json:"source_id"`
	SourceName string `json:"source_name"`
	RunID      string `json:"run_id"`
	Currency   string `json:"currency"`
	Precision  int    `json:"precision"`

	// Records is how many statement lines this run looked at.
	Records int `json:"records"`

	// The run's own tally. Matched means the money agreed; Review and Ambiguous
	// mean a human still has to choose; Unmatched means there is no ledger side.
	Matched   int `json:"matched"`
	Review    int `json:"review"`
	Ambiguous int `json:"ambiguous"`
	Unmatched int `json:"unmatched"`

	// Findings counts everything the pass reported, and how much of it is still
	// open. A resolved finding is history; an open one is work.
	FindingsTotal int `json:"findings_total"`
	FindingsOpen  int `json:"findings_open"`
	FindingsHigh  int `json:"findings_high"`
	FindingsMed   int `json:"findings_medium"`
	FindingsLow   int `json:"findings_low"`

	// NeedsInvestigation is the worst of the open findings, capped.
	NeedsInvestigation []NoticeFinding `json:"needs_investigation"`
	// Truncated is how many open findings did not fit in that list.
	Truncated int `json:"truncated,omitempty"`

	GeneratedAt time.Time `json:"generated_at"`
}

// NeedsAttention reports whether the notice is worth waking somebody for.
//
// A run where everything matched is a good outcome and a bad notification: if the
// quiet days also arrive in the inbox, the noisy days stop being read. The caller
// decides whether to send on this, and it is the only place that decision lives.
func (n *Notice) NeedsAttention() bool {
	if n == nil {
		return false
	}
	return n.FindingsHigh > 0 || n.FindingsOpen > 0 || n.Unmatched > 0 ||
		n.Review > 0 || n.Ambiguous > 0
}

// Subject is the one line that decides whether the message is opened.
func (n *Notice) Subject() string {
	if n == nil {
		return ""
	}
	switch {
	case n.FindingsHigh > 0:
		return fmt.Sprintf("Conciliação %s: %d achado(s) grave(s) para investigar",
			n.SourceName, n.FindingsHigh)
	case n.NeedsAttention():
		return fmt.Sprintf("Conciliação %s: %d item(ns) em aberto",
			n.SourceName, n.FindingsOpen+n.Unmatched+n.Review+n.Ambiguous)
	default:
		return fmt.Sprintf("Conciliação %s: tudo casado", n.SourceName)
	}
}

// Text renders the notice for a channel that only takes text.
//
// Plain sentences and no table: this lands in Slack, in an e-mail client and in a
// webhook payload that somebody will eventually grep, and a monospaced table
// survives none of those.
func (n *Notice) Text() string {
	if n == nil {
		return ""
	}
	var b strings.Builder

	fmt.Fprintf(&b, "%s\n\n", n.Subject())
	fmt.Fprintf(&b, "Extrato: %d linha(s). Casadas: %d. Em revisão: %d. Ambíguas: %d. Sem par no livro: %d.\n",
		n.Records, n.Matched, n.Review, n.Ambiguous, n.Unmatched)

	if n.FindingsTotal == 0 {
		b.WriteString("Nenhuma divergência encontrada.\n")
	} else {
		fmt.Fprintf(&b, "Divergências: %d no total, %d em aberto (%d grave, %d média, %d leve).\n",
			n.FindingsTotal, n.FindingsOpen, n.FindingsHigh, n.FindingsMed, n.FindingsLow)
	}

	if len(n.NeedsInvestigation) > 0 {
		b.WriteString("\nPara investigar:\n")
		for _, f := range n.NeedsInvestigation {
			// The identifier is in the line because the reader is going to need it:
			// whoever sees this in a chat has to be able to say "o exc_1 é o
			// depósito duplicado" without opening the API to find out which one it
			// is.
			fmt.Fprintf(&b, "  - [%s] %s (%s): %s\n", f.Severity, f.Kind, f.ExceptionID, f.Explanation)
			if f.Suggestion != "" {
				fmt.Fprintf(&b, "    → %s\n", f.Suggestion)
			}
		}
		if n.Truncated > 0 {
			fmt.Fprintf(&b, "  ... e mais %d. A lista completa está no run %s.\n", n.Truncated, n.RunID)
		}
	}

	fmt.Fprintf(&b, "\nRun: %s", n.RunID)
	return b.String()
}

// BuildNotice assembles the notice for one run.
//
// The findings are ordered the way an operator reads them: severity first, then
// the largest amount. A notice that led with the alphabetically first account
// would bury the 40.000,00 orphan under a 0,01 rounding difference.
func BuildNotice(src *Source, run *Run, exceptions []*Exception, records int, now time.Time) *Notice {
	if src == nil || run == nil {
		return nil
	}
	precision := src.Precision
	if precision <= 0 {
		precision = 100
	}

	n := &Notice{
		SourceID:    src.ID,
		SourceName:  src.Name,
		RunID:       run.ID,
		Currency:    src.Currency,
		Precision:   precision,
		Records:     records,
		Matched:     run.Matched,
		Review:      run.Review,
		Ambiguous:   run.Ambiguous,
		Unmatched:   run.Unmatched,
		GeneratedAt: now,
	}

	open := make([]*Exception, 0, len(exceptions))
	for _, e := range exceptions {
		if e == nil {
			continue
		}
		n.FindingsTotal++
		switch e.Severity {
		case SeverityHigh:
			n.FindingsHigh++
		case SeverityMedium:
			n.FindingsMed++
		case SeverityLow:
			n.FindingsLow++
		}
		if e.Status == ExcOpen {
			n.FindingsOpen++
			open = append(open, e)
		}
	}

	sort.SliceStable(open, func(i, j int) bool {
		ri, rj := severityRank(open[i].Severity), severityRank(open[j].Severity)
		if ri != rj {
			return ri < rj
		}
		// Larger amounts first. The magnitude, not the signed value: a 40.000,00
		// credit and a 40.000,00 debit are equally urgent.
		ai, aj := absOrZero(open[i].Amount), absOrZero(open[j].Amount)
		return ai.Cmp(aj) > 0
	})

	for i, e := range open {
		if i >= maxNoticeFindings {
			n.Truncated = len(open) - maxNoticeFindings
			break
		}
		n.NeedsInvestigation = append(n.NeedsInvestigation, NoticeFinding{
			ExceptionID: e.ID,
			Kind:        e.Kind,
			Severity:    e.Severity,
			Amount:      FormatAmount(e.Amount, precision),
			Explanation: e.Explanation,
			Suggestion:  e.Suggestion,
		})
	}
	if n.NeedsInvestigation == nil {
		n.NeedsInvestigation = []NoticeFinding{}
	}

	return n
}

// absOrZero is the magnitude of an amount, treating a missing one as zero so it
// sorts last instead of panicking.
func absOrZero(v *big.Int) *big.Int {
	if v == nil {
		return new(big.Int)
	}
	return new(big.Int).Abs(v)
}

// severityRank orders severities the way the panel does.
func severityRank(s string) int {
	switch s {
	case SeverityHigh:
		return 0
	case SeverityMedium:
		return 1
	case SeverityLow:
		return 2
	}
	return 3
}
