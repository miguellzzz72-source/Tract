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
	ve := &ValidationError{}

	if strings.TrimSpace(d.Name) == "" {
		ve.addf("name is required")
	}
	if d.Version <= 0 {
		ve.addf("version must be greater than zero")
	}
	if len(d.Nodes) == 0 {
		ve.addf("graph has no nodes")
		return ve
	}

	// --- node identity and shape -------------------------------------------

	seen := make(map[string]bool, len(d.Nodes))
	triggers := 0

	for i := range d.Nodes {
		n := &d.Nodes[i]
		if strings.TrimSpace(n.ID) == "" {
			ve.addf("node at index %d has an empty id", i)
			continue
		}
		if seen[n.ID] {
			ve.addf("duplicate node id %q", n.ID)
		}
		seen[n.ID] = true

		switch n.Type {
		case NodeTrigger:
			triggers++
		case NodeAction:
			if strings.TrimSpace(n.Activity) == "" {
				ve.addf("action node %q has no activity", n.ID)
			}
		case NodeCondition:
			// A condition node is a router: the predicates live on its outgoing
			// edges (e.g. "currency == USD" / "country == GBR"), so the node
			// itself only needs to be identifiable. Whether it has exits is
			// checked once the edges are indexed.
		case NodeParallel:
			// Fan-out is deliberately not implemented yet. Rejecting it here is
			// better than executing branches sequentially and pretending the
			// semantics are the same.
			ve.addf("node %q: parallel fan-out is not implemented in this version", n.ID)
		case NodeDelay:
			if n.Duration <= 0 {
				ve.addf("delay node %q needs a positive duration", n.ID)
			}
		default:
			ve.addf("node %q has unknown type %q", n.ID, n.Type)
		}
	}

	if triggers == 0 {
		ve.addf("graph has no trigger node")
	}
	if triggers > 1 {
		ve.addf("graph has %d trigger nodes, expected exactly 1", triggers)
	}

	if len(ve.Problems) > 0 {
		return ve
	}

	d.Index()

	// --- edges --------------------------------------------------------------

	incoming := make(map[string]int, len(d.Nodes))
	adj := make(map[string][]string, len(d.Nodes))

	for _, e := range d.Edges {
		from, okFrom := d.Node(e.From)
		if !okFrom {
			ve.addf("edge references unknown source node %q", e.From)
			continue
		}
		if _, okTo := d.Node(e.To); !okTo {
			ve.addf("edge references unknown target node %q", e.To)
			continue
		}
		if e.From == e.To {
			ve.addf("node %q has an edge to itself", e.From)
			continue
		}
		adj[e.From] = append(adj[e.From], e.To)
		incoming[e.To]++

		// A condition node with more than one exit is ambiguous unless every
		// exit says when it applies.
		if from.Type == NodeCondition && len(d.Outgoing(e.From)) > 1 &&
			strings.TrimSpace(e.Condition) == "" {
			ve.addf("condition node %q has multiple exits but the edge to %q has no condition",
				e.From, e.To)
		}
	}

	if len(ve.Problems) > 0 {
		return ve
	}

	// A router with no exits would silently end the run, which looks like
	// success. Reject it instead.
	for i := range d.Nodes {
		n := &d.Nodes[i]
		if n.Type == NodeCondition && len(d.Outgoing(n.ID)) == 0 {
			ve.addf("condition node %q has no outgoing edge", n.ID)
		}
	}

	// Every node except the trigger must be reachable through an edge.
	for i := range d.Nodes {
		n := &d.Nodes[i]
		if n.Type == NodeTrigger {
			continue
		}
		if incoming[n.ID] == 0 {
			ve.addf("node %q is unreachable: no edge points to it", n.ID)
		}
	}

	// --- reachability from the trigger --------------------------------------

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
	for i := range d.Nodes {
		if !reached[d.Nodes[i].ID] {
			ve.addf("node %q is not reachable from the trigger", d.Nodes[i].ID)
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
				ve.addf("graph contains a cycle involving node %q", id)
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
				if dn, ok := d.Node(descendant); ok && dn.Compensate != "" {
					ve.addf("node %q cannot be undone but leads to compensable node %q; "+
						"compensation would be unsound", n.ID, descendant)
				}
			}
		}
	}

	if len(ve.Problems) > 0 {
		return ve
	}
	return nil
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
