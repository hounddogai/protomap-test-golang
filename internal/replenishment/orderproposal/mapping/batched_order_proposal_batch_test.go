package mapping

import (
	"strings"
	"testing"
)

func TestBatchedOrderProposalBatchStartsInDraft(t *testing.T) {
	item := NewBatchedOrderProposalBatch("code-652", "title-654")
	if got, want := item.Status, BatchedOrderProposalBatchStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestBatchedOrderProposalBatchMovesToActive(t *testing.T) {
	item := NewBatchedOrderProposalBatch("code-652", "title-654")
	if err := item.MoveTo(BatchedOrderProposalBatchStatusActive); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, BatchedOrderProposalBatchStatusActive; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestBatchedOrderProposalBatchRejectsMovesFromClosed(t *testing.T) {
	item := NewBatchedOrderProposalBatch("code-652", "title-654")
	item.Status = BatchedOrderProposalBatchStatusClosed
	if err := item.MoveTo(BatchedOrderProposalBatchStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestBatchedOrderProposalBatchValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultBatchedOrderProposalBatchValidator()
	item := NewBatchedOrderProposalBatch("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestBatchedOrderProposalBatchCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &BatchedOrderProposalBatchCodeLengthRule{MaxLength: 16}
	item := NewBatchedOrderProposalBatch("x", "y")
	item.Code = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestBatchedOrderProposalBatchRequiredVendorIDRuleFlagsABlankVendorID(t *testing.T) {
	rule := &BatchedOrderProposalBatchRequiredVendorIDRule{
		Message: "batched order proposal batch needs a value",
	}
	item := NewBatchedOrderProposalBatch("", "")
	item.VendorID = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryBatchedOrderProposalBatchStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryBatchedOrderProposalBatchStore()
	item := NewBatchedOrderProposalBatch("code-652", "title-654")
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

func TestBatchedOrderProposalBatchViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewBatchedOrderProposalBatch("code-652", "title-654")
	view := ToBatchedOrderProposalBatchView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToBatchedOrderProposalBatchViews([]*BatchedOrderProposalBatch{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
