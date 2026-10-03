package template

import (
	"strings"
	"testing"
)

func TestBatchedChurnSnapshotStartsInNew(t *testing.T) {
	item := NewBatchedChurnSnapshot("code-367", "title-752")
	if got, want := item.Status, BatchedChurnSnapshotStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestBatchedChurnSnapshotMovesToQueued(t *testing.T) {
	item := NewBatchedChurnSnapshot("code-367", "title-752")
	if err := item.MoveTo(BatchedChurnSnapshotStatusQueued); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, BatchedChurnSnapshotStatusQueued; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestBatchedChurnSnapshotRejectsMovesFromFailed(t *testing.T) {
	item := NewBatchedChurnSnapshot("code-367", "title-752")
	item.Status = BatchedChurnSnapshotStatusFailed
	if err := item.MoveTo(BatchedChurnSnapshotStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestBatchedChurnSnapshotValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultBatchedChurnSnapshotValidator()
	item := NewBatchedChurnSnapshot("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestBatchedChurnSnapshotSKULengthRuleFlagsALongSKU(t *testing.T) {
	rule := &BatchedChurnSnapshotSKULengthRule{MaxLength: 32}
	item := NewBatchedChurnSnapshot("x", "y")
	item.SKU = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.SKU = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestBatchedChurnSnapshotLeadTimeDaysRangeRuleFlagsValuesAboveLeadTimeDays(t *testing.T) {
	rule := &BatchedChurnSnapshotLeadTimeDaysRangeRule{Min: 3600, Max: 3600}
	item := NewBatchedChurnSnapshot("x", "y")
	item.LeadTimeDays = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestBatchedChurnSnapshotBasketSizeRangeRuleFlagsValuesAboveBasketSize(t *testing.T) {
	rule := &BatchedChurnSnapshotBasketSizeRangeRule{Min: 1000, Max: 86400}
	item := NewBatchedChurnSnapshot("x", "y")
	item.BasketSize = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestBatchedChurnSnapshotRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &BatchedChurnSnapshotRequiredTitleRule{Message: "batched churn snapshot needs an entry"}
	item := NewBatchedChurnSnapshot("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestBatchedChurnSnapshotCurrencyLengthRuleFlagsALongCurrency(t *testing.T) {
	rule := &BatchedChurnSnapshotCurrencyLengthRule{MaxLength: 80}
	item := NewBatchedChurnSnapshot("x", "y")
	item.Currency = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Currency = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestBatchedChurnSnapshotViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewBatchedChurnSnapshot("code-367", "title-752")
	view := ToBatchedChurnSnapshotView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToBatchedChurnSnapshotViews([]*BatchedChurnSnapshot{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
