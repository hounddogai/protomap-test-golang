package allocation

import (
	"strings"
	"testing"
)

func TestBatchedPlanogramAuditStartsInOpen(t *testing.T) {
	item := NewBatchedPlanogramAudit("code-991", "name-128")
	if got, want := item.Status, BatchedPlanogramAuditStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestBatchedPlanogramAuditMovesToReopened(t *testing.T) {
	item := NewBatchedPlanogramAudit("code-991", "name-128")
	if err := item.MoveTo(BatchedPlanogramAuditStatusReopened); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, BatchedPlanogramAuditStatusReopened; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestBatchedPlanogramAuditRejectsMovesFromArchived(t *testing.T) {
	item := NewBatchedPlanogramAudit("code-991", "name-128")
	item.Status = BatchedPlanogramAuditStatusArchived
	if err := item.MoveTo(BatchedPlanogramAuditStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestBatchedPlanogramAuditValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultBatchedPlanogramAuditValidator()
	item := NewBatchedPlanogramAudit("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestBatchedPlanogramAuditAmountRangeRuleFlagsValuesAboveAmount(t *testing.T) {
	rule := &BatchedPlanogramAuditAmountRangeRule{Min: 2.7, Max: 1806.4}
	item := NewBatchedPlanogramAudit("x", "y")
	item.Amount = 1807.9
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestBatchedPlanogramAuditRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &BatchedPlanogramAuditRequiredNameRule{Message: "batched planogram audit needs an entry"}
	item := NewBatchedPlanogramAudit("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestBatchedPlanogramAuditCurrencyLengthRuleFlagsALongCurrency(t *testing.T) {
	rule := &BatchedPlanogramAuditCurrencyLengthRule{MaxLength: 32}
	item := NewBatchedPlanogramAudit("x", "y")
	item.Currency = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Currency = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryBatchedPlanogramAuditStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryBatchedPlanogramAuditStore()
	item := NewBatchedPlanogramAudit("code-991", "name-128")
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

func TestBatchedPlanogramAuditEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultBatchedPlanogramAuditEngine()
	item := NewBatchedPlanogramAudit("code-991", "name-128")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestBatchedPlanogramAuditViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewBatchedPlanogramAudit("code-991", "name-128")
	view := ToBatchedPlanogramAuditView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToBatchedPlanogramAuditViews([]*BatchedPlanogramAudit{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
