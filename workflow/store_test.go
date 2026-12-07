package workflow

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestMemoryDefinitionsFiltersByStatusAndPaginates(t *testing.T) {
	ctx := context.Background()
	store := NewMemoryStore()

	for _, d := range []*Definition{
		{ID: "a", Name: "alpha", Version: 1, Status: StatusActive},
		{ID: "b", Name: "beta", Version: 1, Status: StatusDraft},
		{ID: "c", Name: "gamma", Version: 1, Status: StatusActive},
	} {
		if err := store.SaveDefinition(ctx, d); err != nil {
			t.Fatal(err)
		}
	}

	all, err := store.Definitions(ctx, "", 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 3 || all[0].Name != "alpha" {
		t.Fatalf("expected 3 definitions ordered by name, got %+v", all)
	}

	active, err := store.Definitions(ctx, StatusActive, 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(active) != 2 {
		t.Fatalf("expected 2 active definitions, got %d", len(active))
	}

	page, err := store.Definitions(ctx, "", 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(page) != 1 || page[0].Name != "beta" {
		t.Fatalf("pagination is off: %+v", page)
	}

	empty, err := store.Definitions(ctx, "", 10, 99)
	if err != nil {
		t.Fatal(err)
	}
	if empty == nil || len(empty) != 0 {
		t.Fatalf("an out-of-range offset must yield an empty slice, got %+v", empty)
	}
}

// A status filter must select which version represents a workflow, not drop the
// workflow from the listing. With v1 active and v2 in draft, ?status=active has
// to keep reporting v1 — otherwise opening the editor makes a live workflow
// disappear from every "what is running" view.
func TestMemoryStatusFilterKeepsLiveVersionVisible(t *testing.T) {
	ctx := context.Background()
	store := NewMemoryStore()

	if err := store.SaveDefinition(ctx, &Definition{ID: "a", Name: "alpha", Version: 1, Status: StatusActive}); err != nil {
		t.Fatal(err)
	}
	if err := store.SaveDefinition(ctx, &Definition{ID: "a", Name: "alpha", Version: 2, Status: StatusDraft}); err != nil {
		t.Fatal(err)
	}

	active, err := store.Definitions(ctx, StatusActive, 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(active) != 1 || active[0].Version != 1 {
		t.Fatalf("expected the live v1 to be listed, got %+v", active)
	}

	draft, err := store.Definitions(ctx, StatusDraft, 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(draft) != 1 || draft[0].Version != 2 {
		t.Fatalf("expected the draft v2 to be listed, got %+v", draft)
	}

	all, err := store.Definitions(ctx, "", 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 1 || all[0].Version != 2 {
		t.Fatalf("an unfiltered listing must show the newest version once, got %+v", all)
	}
}

// Renaming a draft is the most common edit there is; it must survive the save.
func TestMemoryRenameOfDraftPersists(t *testing.T) {
	ctx := context.Background()
	store := NewMemoryStore()

	if err := store.SaveDefinition(ctx, &Definition{ID: "a", Name: "before", Version: 1, Status: StatusDraft}); err != nil {
		t.Fatal(err)
	}
	if err := store.SaveDefinition(ctx, &Definition{ID: "a", Name: "after", Version: 1, Status: StatusDraft}); err != nil {
		t.Fatal(err)
	}

	got, err := store.Definition(ctx, "a", 1)
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "after" {
		t.Fatalf("rename was dropped: %q", got.Name)
	}
}

func TestMemorySetDefinitionStatus(t *testing.T) {
	ctx := context.Background()
	store := NewMemoryStore()

	if err := store.SaveDefinition(ctx, &Definition{
		ID: "wf", Name: "pay", Version: 1, Status: StatusDraft,
	}); err != nil {
		t.Fatal(err)
	}
	if err := store.SetDefinitionStatus(ctx, "wf", 1, StatusActive); err != nil {
		t.Fatal(err)
	}

	d, err := store.Definition(ctx, "wf", 1)
	if err != nil {
		t.Fatal(err)
	}
	if d.Status != StatusActive {
		t.Fatalf("expected active, got %s", d.Status)
	}

	if err := store.SetDefinitionStatus(ctx, "wf", 9, StatusActive); !errors.Is(err, ErrNoDefinition) {
		t.Fatalf("expected ErrNoDefinition, got %v", err)
	}
}

func TestMemoryRunsFiltersNewestFirst(t *testing.T) {
	ctx := context.Background()
	store := NewMemoryStore()

	for i, id := range []string{"r1", "r2", "r3"} {
		if err := store.CreateRun(ctx, &Run{
			ID: id, DefinitionID: "wf", DefinitionVersion: 1,
			Status: RunPending, CreatedAt: time.Now().Add(time.Duration(i) * time.Second),
		}); err != nil {
			t.Fatal(err)
		}
	}

	all, err := store.Runs(ctx, "", "", 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 3 || all[0].ID != "r3" {
		t.Fatalf("expected newest first, got %+v", all)
	}

	filtered, err := store.Runs(ctx, "other", "", 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(filtered) != 0 {
		t.Fatalf("expected no runs for another definition, got %d", len(filtered))
	}
}

func TestPermanentErrorSemantics(t *testing.T) {
	if Permanent(nil) != nil {
		t.Fatal("wrapping nil must stay nil")
	}
	err := Permanent(errors.New("declined"))
	if !IsPermanent(err) {
		t.Fatal("expected a permanent error")
	}
	if err.Error() != "declined" {
		t.Fatalf("message not preserved: %q", err.Error())
	}
	if !errors.Is(err, err) {
		t.Fatal("unwrap chain broken")
	}
	if IsPermanent(errors.New("timeout")) {
		t.Fatal("a plain error is retryable")
	}
}

func TestCloneIsDeep(t *testing.T) {
	src := &Definition{
		ID: "wf", Name: "pay", Version: 1, Status: StatusActive,
		Nodes: []Node{{ID: "a", Type: NodeAction, Activity: "x"}},
		Edges: []Edge{{From: "a", To: "a"}},
	}
	cp := src.Clone(2)
	cp.Nodes[0].Activity = "y"

	if src.Nodes[0].Activity != "x" {
		t.Fatal("Clone must not share the node slice with the source")
	}
	if cp.Version != 2 || cp.Status != StatusDraft {
		t.Fatalf("clone should be the next draft, got v%d %s", cp.Version, cp.Status)
	}
	if cp.ID != src.ID || cp.Name != src.Name {
		t.Fatal("clone must keep identity and name")
	}
}

// Opening the next version must be insert-only. An upsert here would let two
// clients that click "new version" at the same moment both compute version 2,
// with the second save silently replacing the first one's graph.
func TestMemoryCreateVersionRefusesExisting(t *testing.T) {
	ctx := context.Background()
	store := NewMemoryStore()

	first := &Definition{ID: "a", Name: "pay", Version: 2, Status: StatusDraft}
	if err := store.CreateVersion(ctx, first); err != nil {
		t.Fatalf("first insert: %v", err)
	}

	second := &Definition{ID: "a", Name: "pay", Version: 2, Status: StatusDraft}
	if err := store.CreateVersion(ctx, second); !errors.Is(err, ErrDefinitionConflict) {
		t.Fatalf("expected ErrDefinitionConflict, got %v", err)
	}

	// The original must survive untouched.
	got, err := store.Definition(ctx, "a", 2)
	if err != nil {
		t.Fatal(err)
	}
	if got.Version != 2 {
		t.Fatalf("unexpected version %d", got.Version)
	}
}
