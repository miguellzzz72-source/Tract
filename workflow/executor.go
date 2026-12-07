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

// DefaultLease is how long a claimed run stays locked to one worker when the
// caller does not specify a lease.
const DefaultLease = 30 * time.Second

// compensatePrefix marks journal rows written by a compensation activity. It is
// also how a resumed run recognises which nodes it has already undone.
const compensatePrefix = "compensate:"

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
	// PriorOutput is set only for compensation activities: it is the recorded
	// output of the step being undone, so the activity knows what to reverse
	// without having to reconstruct it from the run context.
	PriorOutput map[string]any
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
	// Lease is the duration requested from the store when the executor renews
	// the claim it holds. Zero means DefaultLease.
	Lease time.Duration
	// Now is injectable for tests.
	Now func() time.Time
}

func (e *Executor) now() time.Time {
	if e.Now != nil {
		return e.Now()
	}
	return time.Now()
}

func (e *Executor) lease() time.Duration {
	if e.Lease > 0 {
		return e.Lease
	}
	return DefaultLease
}

func (e *Executor) policy(n *Node) RetryPolicy {
	p := n.Retry
	if p.MaxAttempts <= 0 {
		p = e.DefaultRetry
	}
	return p.Normalized()
}

// Execute advances a run as far as it can go. It is safe to call repeatedly and
// safe to call after a crash: completed nodes are skipped, the context they
// produced is rebuilt from the journal, and a node left in "running" state is
// retried under the same idempotency key.
func (e *Executor) Execute(ctx context.Context, runID string) (*Run, error) {
	run, err := e.Store.Run(ctx, runID)
	if err != nil {
		return nil, err
	}
	if run.Status.Terminal() {
		return run, nil
	}
	// Refusing to guess is the point. "Load whatever is current" is how a run
	// ends up executing a graph its journal was not written against.
	if run.DefinitionVersion <= 0 {
		return e.finish(ctx, run, RunFailed,
			"run has no definition version; cannot decide which graph to execute")
	}

	// The definition is loaded by (id, version), never by id alone. A run must
	// execute the graph its journal was written against, even if a newer
	// version has been published since.
	def, err := e.Store.Definition(ctx, run.DefinitionID, run.DefinitionVersion)
	if err != nil {
		return nil, err
	}
	def.Index()

	steps, err := e.Store.Steps(ctx, runID)
	if err != nil {
		return nil, err
	}

	if run.Context == nil {
		run.Context = map[string]any{}
	}

	// Rebuild progress from the journal. Replaying each succeeded step's output
	// into the context is what makes resume correct: a crash between recording
	// a step and persisting the run context would otherwise lose the values
	// that edge conditions branch on, and the run would take a different path
	// than the one its journal describes.
	done := make(map[string]bool, len(steps))
	attempts := make(map[string]int, len(steps))
	delays := make(map[string]time.Time)
	for _, s := range steps {
		if strings.HasPrefix(s.NodeID, compensatePrefix) {
			continue
		}
		if s.Status == StepSucceeded {
			done[s.NodeID] = true
			for k, v := range s.Output {
				run.Context[k] = v
			}
		}
		if s.Attempt > attempts[s.NodeID] {
			attempts[s.NodeID] = s.Attempt
		}
		// A delay node records its deadline so a restart resumes the remaining
		// wait instead of starting the timer over.
		if raw, ok := s.Output["resume_at"].(string); ok {
			if at, perr := time.Parse(time.RFC3339Nano, raw); perr == nil {
				delays[s.NodeID] = at
			}
		}
	}

	// Keep the lease alive while this worker owns it, and stop touching the run
	// if the lease moves to someone else.
	execCtx := ctx
	if run.WorkerID != "" {
		var cancel context.CancelFunc
		execCtx, cancel = context.WithCancel(ctx)
		defer cancel()
		defer e.keepLease(execCtx, cancel, run.ID, run.WorkerID)()
	}

	// A run that died mid-reversal resumes the reversal, not the graph. Without
	// this branch the executor would happily walk forward from current_node and
	// post new money on top of a half-undone flow.
	if run.Status == RunCompensating {
		return e.compensate(execCtx, run, def, done, errors.New(run.Error))
	}

	if run.Status == RunPending {
		run.Status = RunRunning
	}

	current := run.CurrentNode
	if current == "" {
		start, ok := def.Start()
		if !ok {
			return e.finish(execCtx, run, RunFailed, "definition has no trigger node")
		}
		current = start.ID
	}
	run.CurrentNode = current
	if err := e.Store.UpdateRun(execCtx, run); err != nil {
		return nil, err
	}

	for {
		if err := execCtx.Err(); err != nil {
			// Leave the run resumable. The lease will expire and another worker
			// picks it up.
			return run, err
		}

		// Cancellation is checked before each node, not only when the graph
		// runs out: the point of cancelling is that the *next* node does not
		// start. A worker that kept going would move money after the operator
		// was told the run had stopped.
		if err := e.checkNotCancelled(execCtx, run.ID); err != nil {
			return run, err
		}

		node, ok := def.Node(current)
		if !ok {
			return e.finish(execCtx, run, RunFailed, fmt.Sprintf("node %q not found", current))
		}

		if !done[node.ID] {
			out, err := e.execNode(execCtx, run, node, &attempts, delays)
			if err != nil {
				return e.compensate(execCtx, run, def, done, err)
			}
			for k, v := range out {
				run.Context[k] = v
			}
		}

		next, ok, err := e.nextNode(def, node, run.Context)
		if err != nil {
			return e.finish(execCtx, run, RunFailed, err.Error())
		}
		if !ok {
			return e.finish(execCtx, run, RunCompleted, "")
		}

		run.CurrentNode = next
		if err := e.Store.UpdateRun(execCtx, run); err != nil {
			return nil, err
		}
		current = next
	}
}

// checkNotCancelled re-reads the run status between nodes.
//
// It is a second read per node, which is nothing next to a money movement, and
// it buys the guarantee the cancel endpoint promises: no further node starts
// once a run is cancelled.
func (e *Executor) checkNotCancelled(ctx context.Context, runID string) error {
	fresh, err := e.Store.Run(ctx, runID)
	if err != nil {
		// A run that vanished is not this loop's problem to explain; the journal
		// write that follows will surface it.
		if errors.Is(err, ErrNoRun) {
			return nil
		}
		return err
	}
	if fresh.Status == RunCancelled {
		return ErrRunTerminal
	}
	return nil
}

// keepLease renews the lease on a ticker until the returned function is called.
// A lost lease cancels the execution context: continuing would write a second
// worker's attempts into the same journal.
func (e *Executor) keepLease(ctx context.Context, cancel context.CancelFunc, runID, workerID string) func() {
	interval := e.lease() / 3
	if interval <= 0 {
		interval = time.Second
	}

	// The heartbeat owns its own cancellation so stopping it never waits for a
	// tick of the execution context.
	hbCtx, stopHeartbeat := context.WithCancel(ctx)

	done := make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-hbCtx.Done():
				return
			case <-ticker.C:
				// A transient database error must not abort a healthy run, so
				// only a definitive lease loss stops execution.
				renewCtx, cancelRenew := context.WithTimeout(context.Background(), interval)
				err := e.Store.RenewLease(renewCtx, runID, workerID, e.lease())
				cancelRenew()
				if errors.Is(err, ErrLeaseLost) {
					cancel()
					return
				}
			}
		}
	}()
	return func() {
		stopHeartbeat()
		<-done
	}
}

// execNode runs one node, journaling every attempt. It returns the values to
// merge into the run context.
func (e *Executor) execNode(ctx context.Context, run *Run, n *Node, attempts *map[string]int, delays map[string]time.Time) (map[string]any, error) {
	switch n.Type {
	case NodeTrigger, NodeCondition:
		return nil, nil

	case NodeDelay:
		return e.execDelay(ctx, run, n, attempts, delays)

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

			// A business refusal will not become true on the second attempt.
			// Stop here so compensation starts now instead of after the backoff.
			if IsPermanent(err) {
				return nil, fmt.Errorf("node %q failed permanently: %w", n.ID, err)
			}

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

// execDelay waits for a durable deadline.
//
// The deadline is written to the journal before the wait starts, so a restart
// resumes only the remaining time instead of sleeping the full duration again.
// The wait blocks this worker, which is acceptable because the lease is renewed
// in parallel; a delay longer than the lease no longer invites a second worker.
func (e *Executor) execDelay(ctx context.Context, run *Run, n *Node, attempts *map[string]int, delays map[string]time.Time) (map[string]any, error) {
	(*attempts)[n.ID]++
	attempt := (*attempts)[n.ID]

	step := &Step{
		RunID:          run.ID,
		NodeID:         n.ID,
		Attempt:        attempt,
		Status:         StepRunning,
		IdempotencyKey: StepKey(run.ID, n.ID),
		StartedAt:      e.now(),
	}

	deadline, resumed := delays[n.ID]
	if !resumed {
		deadline = e.now().Add(n.Duration)
		step.Output = map[string]any{"resume_at": deadline.UTC().Format(time.RFC3339Nano)}
	}
	if err := e.Store.AppendStep(ctx, step); err != nil {
		return nil, err
	}

	if wait := time.Until(deadline); wait > 0 {
		timer := time.NewTimer(wait)
		defer timer.Stop()
		select {
		case <-timer.C:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}

	finished := e.now()
	step.FinishedAt = &finished
	step.Status = StepSucceeded
	if err := e.Store.UpdateStep(ctx, step); err != nil {
		return nil, err
	}
	return nil, nil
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
//
// It is safe to call on a run that already compensated part of its work: the
// journal says which nodes were undone, and those are skipped. That is what
// makes recovery from a crash mid-compensation possible at all.
func (e *Executor) compensate(ctx context.Context, run *Run, def *Definition, done map[string]bool, cause error) (*Run, error) {
	if run.Status != RunCompensating {
		run.Status = RunCompensating
		run.Error = cause.Error()
		if err := e.Store.UpdateRun(ctx, run); err != nil {
			return nil, err
		}
	}

	steps, err := e.Store.Steps(ctx, run.ID)
	if err != nil {
		return nil, err
	}

	// Nodes whose undo already succeeded must not be undone twice. The refund
	// activity is idempotent, but re-running it would append noise to the
	// journal and hide the real history of the reversal.
	undone := make(map[string]bool, len(steps))
	for _, s := range steps {
		if s.Status != StepSucceeded {
			continue
		}
		if strings.HasPrefix(s.NodeID, compensatePrefix) {
			undone[strings.TrimPrefix(s.NodeID, compensatePrefix)] = true
		}
	}

	// Walk the journal backwards so the last thing done is the first undone.
	compensated := 0
	for i := len(steps) - 1; i >= 0; i-- {
		s := steps[i]
		if s.Status != StepSucceeded || strings.HasPrefix(s.NodeID, compensatePrefix) {
			continue
		}
		if undone[s.NodeID] {
			compensated++
			continue
		}
		n, ok := def.Node(s.NodeID)
		if !ok || n.Compensate == "" {
			continue
		}
		act, ok := e.Activities[n.Compensate]
		if !ok {
			// A declared compensation that is not registered is a graph defect,
			// not a runtime hiccup. Skipping it silently would mark the run
			// compensated while money stayed where the failure left it.
			return e.finish(ctx, run, RunFailed,
				fmt.Sprintf("compensation activity %q for node %q is not registered "+
					"(original error: %v)", n.Compensate, n.ID, cause))
		}
		step := &Step{
			RunID:          run.ID,
			NodeID:         compensatePrefix + n.ID,
			Attempt:        1,
			Status:         StepRunning,
			IdempotencyKey: StepKey(run.ID, compensatePrefix+n.ID),
			StartedAt:      e.now(),
		}
		if err := e.Store.AppendStep(ctx, step); err != nil {
			return nil, err
		}

		out, cerr := act(ctx, ActivityInput{
			RunID:          run.ID,
			NodeID:         n.ID,
			IdempotencyKey: step.IdempotencyKey,
			Config:         n.Config,
			Context:        run.Context,
			PriorOutput:    s.Output,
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
		// Keep the outcome in the journal: an audit trail that says
		// "compensated" without saying what the undo operation returned is
		// only half a trail.
		step.Output = out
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
