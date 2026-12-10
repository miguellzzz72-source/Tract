package workflow

import (
	"fmt"
	"strings"
)

// ValidationError collects every problem found, so an editor can show them all
// at once instead of one per save.
type ValidationError struct {
	Problems []string
}

func (e *ValidationError) Error() string {
	if len(e.Problems) == 1 {
		return "invalid workflow: " + e.Problems[0]
	}
	return fmt.Sprintf("invalid workflow (%d problems): %s",
		len(e.Problems), strings.Join(e.Problems, "; "))
}

func (e *ValidationError) addf(format string, args ...any) {
	e.Problems = append(e.Problems, fmt.Sprintf(format, args...))
}

// Validate performs static analysis on a definition. Everything it catches is a
// compile-time error rather than a runtime surprise, which is the whole point:
// a workflow that cannot be compensated correctly must be rejected before it
// touches real money.
func Validate(d *Definition) error {
	issues := ValidateIssues(d)
	if len(issues) == 0 {
		d.Index()
		return nil
	}
	ve := &ValidationError{Problems: make([]string, 0, len(issues))}
	for _, issue := range issues {
		ve.Problems = append(ve.Problems, issue.Message)
	}
	return ve
}

// ValidationIssue is a graph diagnostic. Code and Path are intended for tools;
// Message remains the human-readable explanation returned by Validate.
type ValidationIssue struct {
	Code    string
	Path    string
	Message string
}

// ValidateIssues runs the same graph checks as Validate with machine-readable
// codes and paths into the definition, without changing the definition.
func ValidateIssues(d *Definition) []ValidationIssue {
	var issues []ValidationIssue
	add := func(code, path, format string, args ...any) {
		issues = append(issues, ValidationIssue{code, path, fmt.Sprintf(format, args...)})
	}

	if strings.TrimSpace(d.Name) == "" {
		add("GRAPH_NAME_REQUIRED", "name", "name is required")
	}
	if d.Version <= 0 {
		add("GRAPH_VERSION", "version", "version must be greater than zero")
	}
	if len(d.Nodes) == 0 {
		add("GRAPH_EMPTY", "nodes", "graph has no nodes")
		return issues
	}

	// --- node identity and shape -------------------------------------------

	nodeIndices := make(map[string]int, len(d.Nodes))
	validIDs := true
	triggers := 0

	for i := range d.Nodes {
		n := &d.Nodes[i]
		path := fmt.Sprintf("nodes[%d]", i)
		_, duplicate := nodeIndices[n.ID]
		switch {
		case strings.TrimSpace(n.ID) == "":
			add("GRAPH_NODE_ID_REQUIRED", path+".id", "node at index %d has an empty id", i)
			validIDs = false
		case duplicate:
			add("GRAPH_DUPLICATE_NODE_ID", path+".id", "duplicate node id %q", n.ID)
			validIDs = false
		default:
			nodeIndices[n.ID] = i
		}

		switch n.Type {
		case NodeTrigger:
			triggers++
		case NodeAction:
			if strings.TrimSpace(n.Activity) == "" {
				add("GRAPH_ACTIVITY_REQUIRED", path+".activity", "action node %q has no activity", n.ID)
			}
		case NodeCondition:
			// A condition node is a router: its predicates live on the edges.
		case NodeParallel:
			// Reject fan-out rather than running branches sequentially.
			add("GRAPH_PARALLEL_UNSUPPORTED", path+".type", "node %q: parallel fan-out is not implemented in this version", n.ID)
		case NodeDelay:
			if n.Duration <= 0 {
				add("GRAPH_DELAY_DURATION", path+".duration", "delay node %q needs a positive duration", n.ID)
			}
		default:
			add("GRAPH_UNKNOWN_NODE_TYPE", path+".type", "node %q has unknown type %q", n.ID, n.Type)
		}
	}

	if triggers == 0 {
		add("GRAPH_NO_TRIGGER", "nodes", "graph has no trigger node")
	}
	if triggers > 1 {
		add("GRAPH_MULTIPLE_TRIGGERS", "nodes", "graph has %d trigger nodes, expected exactly 1", triggers)
	}

	// --- edges --------------------------------------------------------------

	incoming := make(map[string]int, len(d.Nodes))
	adj := make(map[string][]string, len(d.Nodes))

	validEdges := true
	for i, e := range d.Edges {
		path := fmt.Sprintf("edges[%d]", i)
		_, okFrom := nodeIndices[e.From]
		_, okTo := nodeIndices[e.To]
		if !okFrom {
			add("GRAPH_UNKNOWN_SOURCE", path+".from", "edge references unknown source node %q", e.From)
		}
		if !okTo {
			add("GRAPH_UNKNOWN_TARGET", path+".to", "edge references unknown target node %q", e.To)
		}
		if !okFrom || !okTo {
			validEdges = false
			continue
		}
		if e.From == e.To {
			add("GRAPH_SELF_EDGE", path+".to", "node %q has an edge to itself", e.From)
			validEdges = false
			continue
		}
		adj[e.From] = append(adj[e.From], e.To)
		incoming[e.To]++
	}

	// A condition node with more than one exit is ambiguous unless every
	// exit says when it applies.
	for i, e := range d.Edges {
		if from, ok := nodeIndices[e.From]; ok && d.Nodes[from].Type == NodeCondition &&
			len(adj[e.From]) > 1 && strings.TrimSpace(e.Condition) == "" {
			add("GRAPH_CONDITION_REQUIRED", fmt.Sprintf("edges[%d].condition", i),
				"condition node %q has multiple exits but the edge to %q has no condition", e.From, e.To)
		}
	}

	// Later checks follow paths and require unambiguous nodes and edges.
	if !validIDs || !validEdges {
		return issues
	}

	// A router with no exits would silently end the run, which looks like
	// success. Reject it instead.
	for i, n := range d.Nodes {
		if n.Type == NodeCondition && len(adj[n.ID]) == 0 {
			add("GRAPH_CONDITION_NO_EXIT", fmt.Sprintf("nodes[%d]", i), "condition node %q has no outgoing edge", n.ID)
		}
	}

	// Reachability needs a unique starting point. A bad trigger count does
	// not prevent cycle or compensation checks below.
	if triggers == 1 {
		start, _ := d.Start()
		reached := make(map[string]bool, len(d.Nodes))
		queue := []string{start.ID}
		reached[start.ID] = true
		for len(queue) > 0 {
			cur := queue[0]
			queue = queue[1:]
			for _, next := range adj[cur] {
				if !reached[next] {
					reached[next] = true
					queue = append(queue, next)
				}
			}
		}
		for i, n := range d.Nodes {
			if !reached[n.ID] {
				path := fmt.Sprintf("nodes[%d].id", i)
				if incoming[n.ID] == 0 {
					add("GRAPH_UNREACHABLE", path, "node %q is unreachable: no edge points to it", n.ID)
				} else {
					add("GRAPH_UNREACHABLE", path, "node %q is not reachable from the trigger", n.ID)
				}
			}
		}
	}

	// --- cycles -------------------------------------------------------------

	// Financial workflows are expected to be acyclic. A loop would let a run
	// move money indefinitely, so it is rejected rather than bounded.
	const (
		white = 0
		grey  = 1
		black = 2
	)
	color := make(map[string]int, len(d.Nodes))
	var visit func(string) bool
	visit = func(id string) bool {
		color[id] = grey
		for _, next := range adj[id] {
			switch color[next] {
			case grey:
				return true
			case white:
				if visit(next) {
					return true
				}
			}
		}
		color[id] = black
		return false
	}
	for i := range d.Nodes {
		id := d.Nodes[i].ID
		if color[id] == white {
			if visit(id) {
				add("GRAPH_CYCLE", fmt.Sprintf("nodes[%d].id", i), "graph contains a cycle involving node %q", id)
				break
			}
		}
	}

	// --- compensation ordering ---------------------------------------------

	// Once a run passes a node that cannot be undone, compensating anything
	// downstream is fiction. Reject the graph unless no compensation is
	// declared at all.
	hasCompensation := false
	for i := range d.Nodes {
		if d.Nodes[i].Compensate != "" {
			hasCompensation = true
			break
		}
	}
	if hasCompensation {
		for i := range d.Nodes {
			n := &d.Nodes[i]
			// Only operations need to be undoable. A trigger, router or timer
			// changes nothing on its own, so it imposes no ordering constraint.
			if n.Type != NodeAction || n.Compensate != "" {
				continue
			}
			for _, descendant := range reachableFrom(adj, n.ID) {
				if d.Nodes[nodeIndices[descendant]].Compensate != "" {
					add("GRAPH_IRREVERSIBLE_ORDER", fmt.Sprintf("nodes[%d].compensate", i),
						"node %q cannot be undone but leads to compensable node %q; compensation would be unsound", n.ID, descendant)
				}
			}
		}
	}
	return issues
}

// ValidateWithActivities runs the static graph analysis and then checks that
// every activity the graph names is actually registered with the executor.
//
// This is the check that turns a typo into a deploy-time failure instead of a
// runtime one. A graph that calls "ledger.refunds" instead of "ledger.refund"
// passes pure structural validation and then fails with money already moved.
func ValidateWithActivities(d *Definition, registered []string) error {
	if err := Validate(d); err != nil {
		return err
	}

	known := make(map[string]bool, len(registered))
	for _, name := range registered {
		known[name] = true
	}

	ve := &ValidationError{}
	for i := range d.Nodes {
		n := &d.Nodes[i]
		if n.Type != NodeAction {
			continue
		}
		if !known[n.Activity] {
			ve.addf("node %q calls activity %q, which is not registered", n.ID, n.Activity)
		}
		if n.Compensate != "" && !known[n.Compensate] {
			ve.addf("node %q declares compensation %q, which is not registered",
				n.ID, n.Compensate)
		}
	}
	if len(ve.Problems) > 0 {
		return ve
	}
	return nil
}

// reachableFrom returns every node reachable from id, excluding id itself.
func reachableFrom(adj map[string][]string, id string) []string {
	seen := make(map[string]bool)
	var out []string
	queue := append([]string{}, adj[id]...)
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		if seen[cur] || cur == id {
			continue
		}
		seen[cur] = true
		out = append(out, cur)
		queue = append(queue, adj[cur]...)
	}
	return out
}
