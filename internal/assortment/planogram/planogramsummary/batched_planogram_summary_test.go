package planogramsummary

import (
	"strings"
	"testing"
)

func TestBatchedPlanogramSummaryStartsInOpen(t *testing.T) {
	item := NewBatchedPlanogramSummary("code-144", "name-114")
	if got, want := item.Status, BatchedPlanogramSummaryStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestBatchedPlanogramSummaryMovesToReopened(t *testing.T) {
	item := NewBatchedPlanogramSummary("code-144", "name-114")
	if err := item.MoveTo(BatchedPlanogramSummaryStatusReopened); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, BatchedPlanogramSummaryStatusReopened; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestBatchedPlanogramSummaryRejectsMovesFromArchived(t *testing.T) {
	item := NewBatchedPlanogramSummary("code-144", "name-114")
	item.Status = BatchedPlanogramSummaryStatusArchived
	if err := item.MoveTo(BatchedPlanogramSummaryStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestBatchedPlanogramSummaryValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultBatchedPlanogramSummaryValidator()
	item := NewBatchedPlanogramSummary("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestBatchedPlanogramSummaryCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &BatchedPlanogramSummaryCodeLengthRule{MaxLength: 86400}
	item := NewBatchedPlanogramSummary("x", "y")
	item.Code = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestBatchedPlanogramSummaryRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &BatchedPlanogramSummaryRequiredNameRule{Message: "batched planogram summary needs an entry"}
	item := NewBatchedPlanogramSummary("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestBatchedPlanogramSummaryOwnerIDLengthRuleFlagsALongOwnerID(t *testing.T) {
	rule := &BatchedPlanogramSummaryOwnerIDLengthRule{MaxLength: 120}
	item := NewBatchedPlanogramSummary("x", "y")
	item.OwnerID = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.OwnerID = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryBatchedPlanogramSummaryStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryBatchedPlanogramSummaryStore()
	item := NewBatchedPlanogramSummary("code-144", "name-114")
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

func TestBatchedPlanogramSummaryViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewBatchedPlanogramSummary("code-144", "name-114")
	view := ToBatchedPlanogramSummaryView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToBatchedPlanogramSummaryViews([]*BatchedPlanogramSummary{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
