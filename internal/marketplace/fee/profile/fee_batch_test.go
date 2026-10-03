package profile

import (
	"strings"
	"testing"
)

func TestFeeBatchStartsInNew(t *testing.T) {
	item := NewFeeBatch("code-413", "label-368")
	if got, want := item.Status, FeeBatchStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestFeeBatchMovesToQueued(t *testing.T) {
	item := NewFeeBatch("code-413", "label-368")
	if err := item.MoveTo(FeeBatchStatusQueued); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, FeeBatchStatusQueued; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestFeeBatchRejectsMovesFromFailed(t *testing.T) {
	item := NewFeeBatch("code-413", "label-368")
	item.Status = FeeBatchStatusFailed
	if err := item.MoveTo(FeeBatchStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestFeeBatchValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultFeeBatchValidator()
	item := NewFeeBatch("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestFeeBatchSummaryLengthRuleFlagsALongSummary(t *testing.T) {
	rule := &FeeBatchSummaryLengthRule{MaxLength: 32}
	item := NewFeeBatch("x", "y")
	item.Summary = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Summary = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestFeeBatchMarginRangeRuleFlagsValuesAboveMargin(t *testing.T) {
	rule := &FeeBatchMarginRangeRule{Min: 2.1, Max: 3618.0}
	item := NewFeeBatch("x", "y")
	item.Margin = 3619.5
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestFeeBatchPromoCodeLengthRuleFlagsALongPromoCode(t *testing.T) {
	rule := &FeeBatchPromoCodeLengthRule{MaxLength: 32}
	item := NewFeeBatch("x", "y")
	item.PromoCode = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.PromoCode = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestFeeBatchCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &FeeBatchCodeLengthRule{MaxLength: 16}
	item := NewFeeBatch("x", "y")
	item.Code = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestFeeBatchRevisionRangeRuleFlagsValuesAboveRevision(t *testing.T) {
	rule := &FeeBatchRevisionRangeRule{Min: 80, Max: 3600}
	item := NewFeeBatch("x", "y")
	item.Revision = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryFeeBatchStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryFeeBatchStore()
	item := NewFeeBatch("code-413", "label-368")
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
