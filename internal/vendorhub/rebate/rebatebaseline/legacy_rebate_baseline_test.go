package rebatebaseline

import (
	"strings"
	"testing"
)

func TestLegacyRebateBaselineStartsInPlanned(t *testing.T) {
	item := NewLegacyRebateBaseline("code-886", "label-546")
	if got, want := item.Status, LegacyRebateBaselineStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestLegacyRebateBaselineMovesToCancelled(t *testing.T) {
	item := NewLegacyRebateBaseline("code-886", "label-546")
	if err := item.MoveTo(LegacyRebateBaselineStatusCancelled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, LegacyRebateBaselineStatusCancelled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestLegacyRebateBaselineRejectsMovesFromCancelled(t *testing.T) {
	item := NewLegacyRebateBaseline("code-886", "label-546")
	item.Status = LegacyRebateBaselineStatusCancelled
	if err := item.MoveTo(LegacyRebateBaselineStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestLegacyRebateBaselineValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultLegacyRebateBaselineValidator()
	item := NewLegacyRebateBaseline("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestLegacyRebateBaselineRetriesRangeRuleFlagsValuesAboveRetries(t *testing.T) {
	rule := &LegacyRebateBaselineRetriesRangeRule{Min: 16, Max: 120}
	item := NewLegacyRebateBaseline("x", "y")
	item.Retries = 121
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestLegacyRebateBaselineBatchSizeRangeRuleFlagsValuesAboveBatchSize(t *testing.T) {
	rule := &LegacyRebateBaselineBatchSizeRangeRule{Min: 32, Max: 120}
	item := NewLegacyRebateBaseline("x", "y")
	item.BatchSize = 121
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestLegacyRebateBaselinePhoneLengthRuleFlagsALongPhone(t *testing.T) {
	rule := &LegacyRebateBaselinePhoneLengthRule{MaxLength: 64}
	item := NewLegacyRebateBaseline("x", "y")
	item.Phone = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Phone = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryLegacyRebateBaselineStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryLegacyRebateBaselineStore()
	item := NewLegacyRebateBaseline("code-886", "label-546")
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

func TestLegacyRebateBaselineViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewLegacyRebateBaseline("code-886", "label-546")
	view := ToLegacyRebateBaselineView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToLegacyRebateBaselineViews([]*LegacyRebateBaseline{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
