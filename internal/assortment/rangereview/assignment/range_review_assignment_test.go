package assignment

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestRangeReviewAssignmentStartsInProposed(t *testing.T) {
	item := NewRangeReviewAssignment("code-557", "label-286")
	if got, want := item.Status, RangeReviewAssignmentStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRangeReviewAssignmentMovesToApproved(t *testing.T) {
	item := NewRangeReviewAssignment("code-557", "label-286")
	if err := item.MoveTo(RangeReviewAssignmentStatusApproved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RangeReviewAssignmentStatusApproved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRangeReviewAssignmentRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewRangeReviewAssignment("code-557", "label-286")
	item.Status = RangeReviewAssignmentStatusWithdrawn
	if err := item.MoveTo(RangeReviewAssignmentStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryRangeReviewAssignmentStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryRangeReviewAssignmentStore()
	item := NewRangeReviewAssignment("code-557", "label-286")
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

func TestRangeReviewAssignmentEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultRangeReviewAssignmentEngine(flags.NewRegistry())
	item := NewRangeReviewAssignment("code-557", "label-286")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestRangeReviewAssignmentViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewRangeReviewAssignment("code-557", "label-286")
	view := ToRangeReviewAssignmentView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToRangeReviewAssignmentViews([]*RangeReviewAssignment{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
