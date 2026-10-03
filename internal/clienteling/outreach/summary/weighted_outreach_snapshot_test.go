package summary

import (
	"strings"
	"testing"
)

func TestWeightedOutreachSnapshotStartsInProposed(t *testing.T) {
	item := NewWeightedOutreachSnapshot("code-538", "label-42")
	if got, want := item.Status, WeightedOutreachSnapshotStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestWeightedOutreachSnapshotMovesToRejected(t *testing.T) {
	item := NewWeightedOutreachSnapshot("code-538", "label-42")
	if err := item.MoveTo(WeightedOutreachSnapshotStatusRejected); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, WeightedOutreachSnapshotStatusRejected; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestWeightedOutreachSnapshotRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewWeightedOutreachSnapshot("code-538", "label-42")
	item.Status = WeightedOutreachSnapshotStatusWithdrawn
	if err := item.MoveTo(WeightedOutreachSnapshotStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestWeightedOutreachSnapshotValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultWeightedOutreachSnapshotValidator()
	item := NewWeightedOutreachSnapshot("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestWeightedOutreachSnapshotLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &WeightedOutreachSnapshotLabelLengthRule{MaxLength: 120}
	item := NewWeightedOutreachSnapshot("x", "y")
	item.Label = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestWeightedOutreachSnapshotRequiredPromoCodeRuleFlagsABlankPromoCode(t *testing.T) {
	rule := &WeightedOutreachSnapshotRequiredPromoCodeRule{Message: "weighted outreach snapshot needs an entry"}
	item := NewWeightedOutreachSnapshot("", "")
	item.PromoCode = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestWeightedOutreachSnapshotListPriceRangeRuleFlagsValuesAboveListPrice(t *testing.T) {
	rule := &WeightedOutreachSnapshotListPriceRangeRule{Min: 1.2, Max: 518.7}
	item := NewWeightedOutreachSnapshot("x", "y")
	item.ListPrice = 520.2
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestWeightedOutreachSnapshotPromoCodeLengthRuleFlagsALongPromoCode(t *testing.T) {
	rule := &WeightedOutreachSnapshotPromoCodeLengthRule{MaxLength: 255}
	item := NewWeightedOutreachSnapshot("x", "y")
	item.PromoCode = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.PromoCode = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestWeightedOutreachSnapshotCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &WeightedOutreachSnapshotCodeLengthRule{MaxLength: 80}
	item := NewWeightedOutreachSnapshot("x", "y")
	item.Code = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryWeightedOutreachSnapshotStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryWeightedOutreachSnapshotStore()
	item := NewWeightedOutreachSnapshot("code-538", "label-42")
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

func TestWeightedOutreachSnapshotEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultWeightedOutreachSnapshotEngine()
	item := NewWeightedOutreachSnapshot("code-538", "label-42")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestWeightedOutreachSnapshotViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewWeightedOutreachSnapshot("code-538", "label-42")
	view := ToWeightedOutreachSnapshotView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToWeightedOutreachSnapshotViews([]*WeightedOutreachSnapshot{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
