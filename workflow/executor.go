package workflow

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// ActivityInput is what an activity receives.
type ActivityInput struct {
	RunID  string
	NodeID string
	// Attempt is 1-based and only useful for logging; it must never be used as
	// part of a ledger reference.
	Attempt int
	// IdempotencyKey is stable across attempts of the same node. Pass it to the
	// ledger as the transaction reference.
	IdempotencyKey string
	Config         json.RawMessage
	Context        map[string]any
}

// Activity performs one unit of work. Returning an error triggers the retry
// policy; returning nil commits the step.
//
// An activity must be idempotent with respect to IdempotencyKey. The engine
// guarantees at-least-once execution, never exactly-once on its own.
type Activity func(ctx context.Context, in ActivityInput) (map[string]any, error)

// Executor advances runs through their graph.
type Executor struct {
	Store        Store
	Activities   map[string]Activity
	DefaultRetry RetryPolicy
	// Now is injectable for tests.
	Now func() time.Time
}

func (e *Executor) now() time.Time {
	if e.Now != nil {
		return e.Now()
	}
	return time.Now()
}

func (e *Executor) policy(n *Node) RetryPolicy {
	p := n.Retry
	if p.MaxAttempts <= 0 {
		p = e.DefaultRetry
	}
	return p.Normalized()
}

// Execute advances a run as far as it can go. It is safe to call repeatedly and
// safe to call after a crash: completed nodes are skipped, and a node left in
// "running" state is retried under the same idempotency key.
func (e *Executor) Execute(ctx context.Context, runID string) (*Run, error) {
	run, err := e.Store.Run(ctx, runID)
	if err != nil {
		return nil, err
	}
	def, err := e.Store.Definition(ctx, run.DefinitionID)
	if err != nil {
		return nil, err
	}
	def.Index()

	if run.Status.Terminal() {
		return run, nil
	}

	steps, err := e.Store.Steps(ctx, runID)
	if err != nil {
		return nil, err
	}

	done := make(map[string]bool, len(steps))
	attempts := make(map[string]int, len(steps))
	for _, s := range steps {
		if s.Status == StepSucceeded {
			done[s.NodeID] = true
		}
		if s.Attempt > attempts[s.NodeID] {
			attempts[s.NodeID] = s.Attempt
		}
	}

	if run.Status == RunPending {
		run.Status = RunRunning
	}
	if run.Context == nil {
		run.Context = map[string]any{}
	}

	current := run.CurrentNode
	if current == "" {
		start, ok := def.Start()
		if !ok {
			return e.finish(ctx, run, RunFailed, "definition has no trigger node")
		}
		current = start.ID
	}
	run.CurrentNode = current
	if err := e.Store.UpdateRun(ctx, run); err != nil {
		return nil, err
	}

	for {
		if err := ctx.Err(); err != nil {
			// Leave the run resumable. The lease will expire and another worker
			// picks it up.
			return run, err
		}

		node, ok := def.Node(current)
		if !ok {
			return e.finish(ctx, run, RunFailed, fmt.Sprintf("node %q not found", current))
		}

		if !done[node.ID] {
			out, err := e.execNode(ctx, run, node, &attempts)
			if err != nil {
				return e.compensate(ctx, run, def, done, err)
			}
			for k, v := range out {
				run.Context[k] = v
			}
		}

		next, ok, err := e.nextNode(def, node, run.Context)
		if err != nil {
			return e.finish(ctx, run, RunFailed, err.Error())
		}
		if !ok {
			return e.finish(ctx, run, RunCompleted, "")
		}

		run.CurrentNode = next
		if err := e.Store.UpdateRun(ctx, run); err != nil {
			return nil, err
		}
		current = next
	}
}

// execNode runs one node, journaling every attempt. It returns the values to
// merge into the run context.
func (e *Executor) execNode(ctx context.Context, run *Run, n *Node, attempts *map[string]int) (map[string]any, error) {
	switch n.Type {
	case NodeTrigger, NodeCondition:
		return nil, nil

	case NodeDelay:
		timer := time.NewTimer(n.Duration)
		defer timer.Stop()
		select {
		case <-timer.C:
			return nil, nil
		case <-ctx.Done():
			return nil, ctx.Err()
		}

	case NodeAction:
		act, ok := e.Activities[n.Activity]
		if !ok {
			return nil, fmt.Errorf("activity %q is not registered", n.Activity)
		}
		policy := e.policy(n)
		key := StepKey(run.ID, n.ID)

		var lastErr error
		for i := 0; i < policy.MaxAttempts; i++ {
			(*attempts)[n.ID]++
			attempt := (*attempts)[n.ID]

			step := &Step{
				RunID:          run.ID,
				NodeID:         n.ID,
				Attempt:        attempt,
				Status:         StepRunning,
				IdempotencyKey: key,
				StartedAt:      e.now(),
			}
			if err := e.Store.AppendStep(ctx, step); err != nil {
				return nil, err
			}

			out, err := act(ctx, ActivityInput{
				RunID:          run.ID,
				NodeID:         n.ID,
				Attempt:        attempt,
				IdempotencyKey: key,
				Config:         n.Config,
				Context:        run.Context,
			})

			finished := e.now()
			step.FinishedAt = &finished
			if err == nil {
				step.Status = StepSucceeded
				step.Output = out
				if uerr := e.Store.UpdateStep(ctx, step); uerr != nil {
					return nil, uerr
				}
				return out, nil
			}

			step.Status = StepFailed
			step.Error = err.Error()
			if uerr := e.Store.UpdateStep(ctx, step); uerr != nil {
				return nil, uerr
			}
			lastErr = err

			// Do not sleep after the final attempt.
			if i < policy.MaxAttempts-1 {
				select {
				case <-time.After(policy.Backoff):
				case <-ctx.Done():
					return nil, ctx.Err()
				}
			}
		}
		return nil, fmt.Errorf("node %q failed after %d attempts: %w",
			n.ID, policy.MaxAttempts, lastErr)

	default:
		return nil, fmt.Errorf("node %q has unsupported type %q", n.ID, n.Type)
	}
}

// nextNode picks the edge to follow. Edges are evaluated in declaration order;
// the first one whose condition is empty or true wins.
func (e *Executor) nextNode(def *Definition, n *Node, ctxMap map[string]any) (string, bool, error) {
	edges := def.Outgoing(n.ID)
	if len(edges) == 0 {
		return "", false, nil
	}
	for _, ed := range edges {
		if strings.TrimSpace(ed.Condition) == "" {
			return ed.To, true, nil
		}
		ok, err := EvalCondition(ed.Condition, ctxMap)
		if err != nil {
			return "", false, fmt.Errorf("edge %s->%s: %w", ed.From, ed.To, err)
		}
		if ok {
			return ed.To, true, nil
		}
	}
	return "", false, nil
}

// compensate runs the undo activities of completed nodes in reverse order, then
// marks the run compensated. A run with nothing to undo is simply failed.
func (e *Executor) compensate(ctx context.Context, run *Run, def *Definition, done map[string]bool, cause error) (*Run, error) {
	run.Status = RunCompensating
	run.Error = cause.Error()
	if err := e.Store.UpdateRun(ctx, run); err != nil {
		return nil, err
	}

	steps, err := e.Store.Steps(ctx, run.ID)
	if err != nil {
		return nil, err
	}

	// Walk the journal backwards so the last thing done is the first undone.
	compensated := 0
	for i := len(steps) - 1; i >= 0; i-- {
		s := steps[i]
		if s.Status != StepSucceeded {
			continue
		}
		n, ok := def.Node(s.NodeID)
		if !ok || n.Compensate == "" {
			continue
		}
		act, ok := e.Activities[n.Compensate]
		if !ok {
			continue
		}
		step := &Step{
			RunID:          run.ID,
			NodeID:         "compensate:" + n.ID,
			Attempt:        1,
			Status:         StepRunning,
			IdempotencyKey: StepKey(run.ID, "compensate:"+n.ID),
			StartedAt:      e.now(),
		}
		if err := e.Store.AppendStep(ctx, step); err != nil {
			return nil, err
		}

		_, cerr := act(ctx, ActivityInput{
			RunID:          run.ID,
			NodeID:         n.ID,
			IdempotencyKey: step.IdempotencyKey,
			Config:         n.Config,
			Context:        run.Context,
		})

		finished := e.now()
		step.FinishedAt = &finished
		if cerr != nil {
			step.Status = StepFailed
			step.Error = cerr.Error()
			_ = e.Store.UpdateStep(ctx, step)
			// Compensation failure is the worst case: money may be stuck. Stop
			// here and leave the run failed so a human can intervene.
			return e.finish(ctx, run, RunFailed,
				fmt.Sprintf("compensation of %q failed: %v (original error: %v)",
					n.ID, cerr, cause))
		}
		step.Status = StepSucceeded
		_ = e.Store.UpdateStep(ctx, step)
		compensated++
	}

	if compensated == 0 {
		return e.finish(ctx, run, RunFailed, cause.Error())
	}
	return e.finish(ctx, run, RunCompensated, cause.Error())
}

func (e *Executor) finish(ctx context.Context, run *Run, status RunStatus, msg string) (*Run, error) {
	now := e.now()
	run.Status = status
	run.FinishedAt = &now
	if msg != "" {
		run.Error = msg
	}
	if err := e.Store.UpdateRun(ctx, run); err != nil {
		return nil, err
	}
	return run, nil
}

// EvalCondition evaluates a deliberately small expression language:
//
//	key == value
//	key != value
//
// Values may be quoted strings, numbers, or bare words. This is intentionally
// not a scripting language: predicates in a financial workflow should be
// reviewable at a glance, not Turing-complete.
func EvalCondition(expr string, ctxMap map[string]any) (bool, error) {
	expr = strings.TrimSpace(expr)
	if expr == "" {
		return true, nil
	}

	var key, op, raw string
	if i := strings.Index(expr, "!="); i >= 0 {
		key, op, raw = expr[:i], "!=", expr[i+2:]
	} else if i := strings.Index(expr, "=="); i >= 0 {
		key, op, raw = expr[:i], "==", expr[i+2:]
	} else {
		return false, errors.New("condition must contain == or !=")
	}

	key = strings.TrimSpace(key)
	want := strings.Trim(strings.TrimSpace(raw), `"'`)

	got, exists := ctxMap[key]
	if !exists {
		// A missing key is not an error; it simply does not match.
		return op == "!=", nil
	}

	equal := fmt.Sprint(got) == want
	if !equal {
		// Allow numeric comparison across int/float representations.
		if a, err1 := strconv.ParseFloat(fmt.Sprint(got), 64); err1 == nil {
			if b, err2 := strconv.ParseFloat(want, 64); err2 == nil {
				equal = a == b
			}
		}
	}

	if op == "==" {
		return equal, nil
	}
	return !equal, nil
}
