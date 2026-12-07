// Package workflow implements durable, journal-based workflow execution for
// financial operations.
//
// The design is deliberately not a deterministic-replay engine. Every step of a
// financial workflow is an external call that is already idempotent (the ledger
// enforces a unique reference), so the engine only needs to remember the
// outcome of each attempt. That journal lives in PostgreSQL and lets any worker
// resume a run after a crash.
package workflow

import (
	"encoding/json"
	"sort"
	"time"
)

// NodeType enumerates the kinds of node a graph may contain.
type NodeType string

const (
	// NodeTrigger is the entry point. Exactly one per graph.
	NodeTrigger NodeType = "trigger"
	// NodeAction calls a registered activity.
	NodeAction NodeType = "action"
	// NodeCondition branches on an expression evaluated against the context.
	NodeCondition NodeType = "condition"
	// NodeParallel fans out to several outgoing edges and waits for all of them.
	NodeParallel NodeType = "parallel"
	// NodeDelay is a durable timer.
	NodeDelay NodeType = "delay"
)

// RunStatus is the lifecycle of a single execution.
type RunStatus string

const (
	RunPending      RunStatus = "pending"
	RunRunning      RunStatus = "running"
	RunCompleted    RunStatus = "completed"
	RunFailed       RunStatus = "failed"
	RunCompensating RunStatus = "compensating"
	RunCompensated  RunStatus = "compensated"
	RunCancelled    RunStatus = "cancelled"
)

// StepStatus is the lifecycle of a single node attempt.
type StepStatus string

const (
	StepRunning     StepStatus = "running"
	StepSucceeded   StepStatus = "succeeded"
	StepFailed      StepStatus = "failed"
	StepCompensated StepStatus = "compensated"
)

// Terminal reports whether no further transition is possible.
func (s RunStatus) Terminal() bool {
	switch s {
	case RunCompleted, RunFailed, RunCompensated, RunCancelled:
		return true
	}
	return false
}

// RetryPolicy controls how a failing node is retried.
type RetryPolicy struct {
	MaxAttempts int           `json:"max_attempts,omitempty"`
	Backoff     time.Duration `json:"backoff,omitempty"`
}

// Normalized applies defaults. MaxAttempts 0 means "use the engine default".
func (r RetryPolicy) Normalized() RetryPolicy {
	if r.MaxAttempts <= 0 {
		r.MaxAttempts = 3
	}
	if r.Backoff <= 0 {
		r.Backoff = time.Second
	}
	return r
}

// Position is the canvas coordinate of a node.
//
// The engine ignores it completely. It lives in the node document so the visual
// editor can persist the layout in the same JSON the executor reads — one
// document, no side table to keep in sync, no chance of a saved graph opening
// as a pile of overlapping boxes.
type Position struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

// Node is a single step in the graph.
type Node struct {
	ID   string   `json:"id"`
	Type NodeType `json:"type"`
	Name string   `json:"name,omitempty"`
	// Activity is the registered activity name, required for action nodes.
	Activity string `json:"activity,omitempty"`
	// Compensate is the activity that undoes this node. A node without one is
	// treated as irreversible.
	Compensate string `json:"compensate,omitempty"`
	// Condition is the expression evaluated by condition nodes.
	Condition string `json:"condition,omitempty"`
	// Duration is used by delay nodes.
	Duration time.Duration `json:"duration,omitempty"`
	// Retry overrides the engine default.
	Retry RetryPolicy `json:"retry,omitempty"`
	// Config is passed verbatim to the activity.
	Config json.RawMessage `json:"config,omitempty"`
	// Position is editor metadata; the executor never reads it.
	Position *Position `json:"position,omitempty"`
}

// Edge connects two nodes. Condition is evaluated on the run context and
// decides whether the edge is taken.
type Edge struct {
	From      string `json:"from"`
	To        string `json:"to"`
	Condition string `json:"condition,omitempty"`
	Label     string `json:"label,omitempty"`
}

// Definition status values.
const (
	StatusDraft    = "draft"
	StatusActive   = "active"
	StatusArchived = "archived"
)

// Definition is an immutable, versioned graph.
//
// Identity is the pair (ID, Version), not ID alone. A published version is
// never edited: changing a flow means publishing the next version, so a run
// recorded against version 3 keeps being explainable after version 4 exists.
// The ID names the family; the version names the exact graph.
type Definition struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Version int    `json:"version"`
	Status  string `json:"status"`
	Nodes   []Node `json:"nodes"`
	Edges   []Edge `json:"edges"`

	CreatedAt time.Time `json:"created_at"`

	byID map[string]*Node
}

// Clone returns a deep copy carrying a new version number, ready to be edited
// as the next draft. The copy starts detached from the stored definition, so a
// caller can mutate it without touching the version it was derived from.
func (d *Definition) Clone(version int) *Definition {
	out := &Definition{
		ID:        d.ID,
		Name:      d.Name,
		Version:   version,
		Status:    StatusDraft,
		Nodes:     make([]Node, len(d.Nodes)),
		Edges:     make([]Edge, len(d.Edges)),
		CreatedAt: d.CreatedAt,
	}
	copy(out.Nodes, d.Nodes)
	copy(out.Edges, d.Edges)
	return out
}

// CloneGraph returns a copy of the graph with a fresh node index, preserving
// identity and lifecycle fields. Used by the store to hand callers a value they
// cannot use to mutate stored state.
func (d *Definition) CloneGraph() *Definition {
	out := *d
	out.Nodes = make([]Node, len(d.Nodes))
	out.Edges = make([]Edge, len(d.Edges))
	copy(out.Nodes, d.Nodes)
	copy(out.Edges, d.Edges)
	out.byID = nil
	return &out
}

// Index builds the lookup table. Safe to call repeatedly.
func (d *Definition) Index() {
	d.byID = make(map[string]*Node, len(d.Nodes))
	for i := range d.Nodes {
		d.byID[d.Nodes[i].ID] = &d.Nodes[i]
	}
}

// Node returns the node with the given id.
func (d *Definition) Node(id string) (*Node, bool) {
	if d.byID == nil {
		d.Index()
	}
	n, ok := d.byID[id]
	return n, ok
}

// Start returns the single trigger node.
func (d *Definition) Start() (*Node, bool) {
	for i := range d.Nodes {
		if d.Nodes[i].Type == NodeTrigger {
			return &d.Nodes[i], true
		}
	}
	return nil, false
}

// Outgoing returns the edges leaving a node, in declaration order.
func (d *Definition) Outgoing(id string) []Edge {
	var out []Edge
	for _, e := range d.Edges {
		if e.From == id {
			out = append(out, e)
		}
	}
	return out
}

// Run is one execution of a definition.
type Run struct {
	ID           string
	DefinitionID string
	// DefinitionVersion is recorded so a run remains explainable after the
	// definition is archived or a newer version is published. It is also part
	// of the definition's identity: the executor loads (ID, Version), never
	// "whatever is current".
	DefinitionVersion int
	Status            RunStatus
	Input             map[string]any
	Context           map[string]any
	CurrentNode       string
	Error             string
	// WorkerID is the worker holding the lease. It is set by ClaimRun and is
	// empty for runs created but not yet claimed; the executor uses it to know
	// whether it owns the lease and must renew it.
	WorkerID   string
	CreatedAt  time.Time
	FinishedAt *time.Time
}

// Clone returns a deep copy of the run.
//
// The memory store hands out clones rather than its own pointers. Without that,
// a caller mutating the run it just read would change stored state without an
// UpdateRun — so the guard that freezes a terminal run would hold against
// Postgres and silently not hold in tests, which is the worst possible split.
func (r *Run) Clone() *Run {
	cp := *r
	cp.Input = cloneAnyMap(r.Input)
	cp.Context = cloneAnyMap(r.Context)
	if r.FinishedAt != nil {
		finished := *r.FinishedAt
		cp.FinishedAt = &finished
	}
	return &cp
}

// cloneAnyMap copies a shallow map of arbitrary values. Nested structures are
// shared, which is enough here: the engine only ever replaces top-level keys.
func cloneAnyMap(in map[string]any) map[string]any {
	if in == nil {
		return nil
	}
	out := make(map[string]any, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

// Step is one attempt at one node. Steps are append-only.
type Step struct {
	RunID          string
	NodeID         string
	Attempt        int
	Status         StepStatus
	Output         map[string]any
	Error          string
	IdempotencyKey string
	StartedAt      time.Time
	FinishedAt     *time.Time
}

// StepKey builds the idempotency key for a node.
//
// It deliberately excludes the attempt number. A retry after a timeout must
// collide with the original ledger reference, so the ledger rejects the
// duplicate (409) instead of posting the money twice. The attempt number is
// bookkeeping for the journal, not part of the identity of the operation.
//
// This is the seam that makes the whole engine safe: the workflow layer allows
// many attempts, the ledger allows exactly one posting, and the unique
// constraint on transactions.reference is what enforces it.
func StepKey(runID, nodeID string) string {
	return runID + ":" + nodeID
}

// SortedNodeIDs returns node ids in stable order, for deterministic output.
func (d *Definition) SortedNodeIDs() []string {
	ids := make([]string, 0, len(d.Nodes))
	for _, n := range d.Nodes {
		ids = append(ids, n.ID)
	}
	sort.Strings(ids)
	return ids
}
