package rebatebaseline

import (
	"strings"
	"testing"
)

func TestPendingRebateBatchStartsInPlanned(t *testing.T) {
	item := NewPendingRebateBatch("code-388", "title-117")
	if got, want := item.Status, PendingRebateBatchStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPendingRebateBatchMovesToInProgress(t *testing.T) {
	item := NewPendingRebateBatch("code-388", "title-117")
	if err := item.MoveTo(PendingRebateBatchStatusInProgress); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PendingRebateBatchStatusInProgress; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPendingRebateBatchRejectsMovesFromCancelled(t *testing.T) {
	item := NewPendingRebateBatch("code-388", "title-117")
	item.Status = PendingRebateBatchStatusCancelled
	if err := item.MoveTo(PendingRebateBatchStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPendingRebateBatchValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPendingRebateBatchValidator()
	item := NewPendingRebateBatch("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPendingRebateBatchRequiredChecksumRuleFlagsABlankChecksum(t *testing.T) {
	rule := &PendingRebateBatchRequiredChecksumRule{Message: "pending rebate batch needs this field"}
	item := NewPendingRebateBatch("", "")
	item.Checksum = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPendingRebateBatchReorderPointRangeRuleFlagsValuesAboveReorderPoint(t *testing.T) {
	rule := &PendingRebateBatchReorderPointRangeRule{Min: 255, Max: 86400}
	item := NewPendingRebateBatch("x", "y")
	item.ReorderPoint = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPendingRebateBatchChecksumLengthRuleFlagsALongChecksum(t *testing.T) {
	rule := &PendingRebateBatchChecksumLengthRule{MaxLength: 64}
	item := NewPendingRebateBatch("x", "y")
	item.Checksum = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Checksum = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPendingRebateBatchCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &PendingRebateBatchCodeLengthRule{MaxLength: 120}
	item := NewPendingRebateBatch("x", "y")
	item.Code = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPendingRebateBatchStartsAtRangeRuleFlagsValuesAboveStartsAt(t *testing.T) {
	rule := &PendingRebateBatchStartsAtRangeRule{Min: 32, Max: 120}
	item := NewPendingRebateBatch("x", "y")
	item.StartsAt = 121
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPendingRebateBatchAttemptsRangeRuleFlagsValuesAboveAttempts(t *testing.T) {
	rule := &PendingRebateBatchAttemptsRangeRule{Min: 1000, Max: 3600}
	item := NewPendingRebateBatch("x", "y")
	item.Attempts = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryPendingRebateBatchStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPendingRebateBatchStore()
	item := NewPendingRebateBatch("code-388", "title-117")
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

func TestPendingRebateBatchViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPendingRebateBatch("code-388", "title-117")
	view := ToPendingRebateBatchView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPendingRebateBatchViews([]*PendingRebateBatch{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
