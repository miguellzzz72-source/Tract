// Package dsl compiles financial workflow YAML into the existing workflow
// definition. It does not execute steps or post to the ledger.
package dsl

import (
	"context"
	"regexp"
	"sort"
	"time"

	"github.com/miguellzzz72-source/tract/workflow"
)

// Compile returns a draft definition, or a nil definition and all diagnostics
// the compiler could establish. A nil ledger runs only the offline checks;
// passing a LedgerFacts snapshot also checks accounts and reachable balances.
func Compile(ctx context.Context, source []byte, ledger LedgerFacts) (*workflow.Definition, []Diagnostic) {
	c := &compiler{locations: make(map[string]location)}
	root := c.parse(source)
	if root.node == nil {
		return nil, c.diagnostics
	}
	doc := root.object("id", "name", "version", "nodes", "edges")
	def := &workflow.Definition{
		ID:      doc.get("id").requiredText(),
		Name:    doc.get("name").text(),
		Status:  workflow.StatusDraft,
		Version: 1,
	}
	if v, ok := doc.get("version").integer(); ok {
		def.Version = v
	}
	var transfers []*transfer
	for _, entry := range doc.get("nodes").list(512) {
		node, transfer := compileNode(entry)
		def.Nodes = append(def.Nodes, node)
		transfers = append(transfers, transfer)
	}
	for _, entry := range doc.get("edges").list(2048) {
		edge := entry.object("from", "to", "condition", "label")
		predicate := edge.get("condition")
		condition := predicate.text()
		// A missing context key is a valid input to EvalCondition; we only
		// need its syntax error, not the result of evaluating the predicate.
		if _, err := workflow.EvalCondition(condition, nil); err != nil {
			predicate.error("INVALID_CONDITION", "%v", err)
		}
		def.Edges = append(def.Edges, workflow.Edge{
			From: edge.get("from").text(), To: edge.get("to").text(),
			Condition: condition, Label: edge.get("label").text(),
		})
	}

	graph := workflow.ValidateIssues(def)
	for _, issue := range graph {
		c.add(issue.Code, issue.Path, issue.Message)
	}
	if ledger != nil {
		c.checkLedger(ctx, ledger, def, transfers, len(graph) == 0)
	}
	if len(c.diagnostics) == 0 {
		return def, nil
	}
	sort.SliceStable(c.diagnostics, func(i, j int) bool {
		a, b := c.diagnostics[i], c.diagnostics[j]
		if a.Line != b.Line {
			return a.Line < b.Line
		}
		return a.Column < b.Column
	})
	return nil, c.diagnostics
}

// Colons are reserved for the executor's journal and idempotency suffixes.
var nodeID = regexp.MustCompile(`^[a-zA-Z0-9_-]+$`)

func compileNode(entry value) (workflow.Node, *transfer) {
	o := entry.object("id", "type", "name", "activity", "compensate", "idempotency", "retry", "duration", "config")
	n := workflow.Node{
		ID:         o.get("id").text(),
		Type:       workflow.NodeType(o.get("type").text()),
		Name:       o.get("name").text(),
		Activity:   o.get("activity").text(),
		Compensate: o.get("compensate").text(),
		Duration:   duration(o.get("duration")),
	}
	if n.ID != "" && !nodeID.MatchString(n.ID) {
		o.get("id").error("INVALID_NODE_ID", "use only letters, digits, hyphens and underscores for node IDs")
	}
	retry := o.get("retry").object("max_attempts", "backoff")
	if count, ok := retry.get("max_attempts").integer(); ok {
		if count <= 0 {
			retry.get("max_attempts").error("INVALID_RETRY", "max_attempts must be positive")
		}
		n.Retry.MaxAttempts = count
	}
	n.Retry.Backoff = duration(retry.get("backoff"))
	if n.Type != workflow.NodeAction {
		for _, name := range []string{"activity", "compensate", "idempotency", "config"} {
			if v := o.get(name); v.node != nil {
				v.error("ACTION_FIELD", "%s is only valid on an action node", name)
			}
		}
		return n, nil
	}

	// A YAML field cannot make an arbitrary activity safe to retry. Ledger and
	// payment steps use the engine's run_id:node_id key, and the author cannot
	// supply their own. Initiate/authorize/payout/transfer forward that key to the
	// provider; capture and refund derive their own from the target and amount,
	// because the provider contract carries no key for them.
	// Compensation stays limited to ledger.refund until payment refund
	// compensation has its own executor-level test.
	if key := o.get("idempotency"); key.node != nil && key.text() != "step" {
		key.error("MISSING_IDEMPOTENCY", "idempotency must use the workflow step key")
	}
	if n.Compensate != "" && n.Compensate != "ledger.refund" {
		o.get("compensate").error("MISSING_IDEMPOTENCY", "no verified idempotency strategy for compensation %q", n.Compensate)
	}
	switch n.Activity {
	case "ledger.transfer":
		transfer, config := compileTransfer(o.get("config"))
		n.Config = config
		return n, transfer
	case "ledger.refund":
		o.get("activity").error("COMPENSATION_ONLY", "ledger.refund only runs as transfer compensation")
	case "payment.initiate", "payment.authorize", "payment.capture", "payment.refund", "payment.payout", "payment.transfer":
		n.Config = compilePayment(n.Activity, o.get("config"))
		return n, nil
	case "":
		// The shared graph validator diagnoses missing activities.
	default:
		o.get("activity").error("MISSING_IDEMPOTENCY", "no verified idempotency strategy for activity %q", n.Activity)
	}
	return n, nil
}

func duration(v value) time.Duration {
	if v.node == nil {
		return 0
	}
	d, err := time.ParseDuration(v.text())
	if err != nil || d <= 0 {
		v.error("INVALID_DURATION", "expected a positive duration such as 100ms or 1s")
		return 0
	}
	return d
}
