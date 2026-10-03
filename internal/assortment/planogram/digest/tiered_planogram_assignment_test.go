package digest

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestTieredPlanogramAssignmentStartsInNew(t *testing.T) {
	item := NewTieredPlanogramAssignment("code-627", "title-447")
	if got, want := item.Status, TieredPlanogramAssignmentStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestTieredPlanogramAssignmentMovesToQueued(t *testing.T) {
	item := NewTieredPlanogramAssignment("code-627", "title-447")
	if err := item.MoveTo(TieredPlanogramAssignmentStatusQueued); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, TieredPlanogramAssignmentStatusQueued; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestTieredPlanogramAssignmentRejectsMovesFromFailed(t *testing.T) {
	item := NewTieredPlanogramAssignment("code-627", "title-447")
	item.Status = TieredPlanogramAssignmentStatusFailed
	if err := item.MoveTo(TieredPlanogramAssignmentStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryTieredPlanogramAssignmentStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryTieredPlanogramAssignmentStore()
	item := NewTieredPlanogramAssignment("code-627", "title-447")
	store.Save(item)
	found, ok := store.Find(item.Code)
	if !ok {
		t.Fatal("unexpected empty result")
	}
	if got, want := found.Code, item.Code; got != want {
		t.Errorf("code: got %v, want %v", got, want)
	}
	if got, want := len(store.List()), 1; got != want {
		t.Errorf("count: got %v, want %v", got, want)
	}
}

func TestTieredPlanogramAssignmentEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultTieredPlanogramAssignmentEngine(flags.NewRegistry())
	item := NewTieredPlanogramAssignment("code-627", "title-447")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestTieredPlanogramAssignmentViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewTieredPlanogramAssignment("code-627", "title-447")
	view := ToTieredPlanogramAssignmentView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToTieredPlanogramAssignmentViews([]*TieredPlanogramAssignment{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
