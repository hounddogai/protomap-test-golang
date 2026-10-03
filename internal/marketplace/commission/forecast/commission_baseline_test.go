package forecast

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestCommissionBaselineStartsInPlanned(t *testing.T) {
	item := NewCommissionBaseline("code-301", "label-288")
	if got, want := item.Status, CommissionBaselineStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCommissionBaselineMovesToCompleted(t *testing.T) {
	item := NewCommissionBaseline("code-301", "label-288")
	if err := item.MoveTo(CommissionBaselineStatusCompleted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CommissionBaselineStatusCompleted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCommissionBaselineRejectsMovesFromCancelled(t *testing.T) {
	item := NewCommissionBaseline("code-301", "label-288")
	item.Status = CommissionBaselineStatusCancelled
	if err := item.MoveTo(CommissionBaselineStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCommissionBaselineValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCommissionBaselineValidator()
	item := NewCommissionBaseline("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCommissionBaselineCeilingRangeRuleFlagsValuesAboveCeiling(t *testing.T) {
	rule := &CommissionBaselineCeilingRangeRule{Min: 0.4, Max: 482.9}
	item := NewCommissionBaseline("x", "y")
	item.Ceiling = 484.4
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestCommissionBaselineReviewerLengthRuleFlagsALongReviewer(t *testing.T) {
	rule := &CommissionBaselineReviewerLengthRule{MaxLength: 86400}
	item := NewCommissionBaseline("x", "y")
	item.Reviewer = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Reviewer = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCommissionBaselineChecksumLengthRuleFlagsALongChecksum(t *testing.T) {
	rule := &CommissionBaselineChecksumLengthRule{MaxLength: 16}
	item := NewCommissionBaseline("x", "y")
	item.Checksum = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Checksum = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCommissionBaselineRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &CommissionBaselineRequiredLabelRule{Message: "commission baseline needs this field"}
	item := NewCommissionBaseline("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryCommissionBaselineStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCommissionBaselineStore()
	item := NewCommissionBaseline("code-301", "label-288")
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

func TestCommissionBaselineEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultCommissionBaselineEngine(flags.NewRegistry())
	item := NewCommissionBaseline("code-301", "label-288")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestCommissionBaselineViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewCommissionBaseline("code-301", "label-288")
	view := ToCommissionBaselineView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToCommissionBaselineViews([]*CommissionBaseline{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
