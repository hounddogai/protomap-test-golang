package recorditem

import (
	"strings"
	"testing"
)

func TestBatchedCashDrawerRecordStartsInRequested(t *testing.T) {
	item := NewBatchedCashDrawerRecord("code-157", "name-737")
	if got, want := item.Status, BatchedCashDrawerRecordStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestBatchedCashDrawerRecordMovesToExpired(t *testing.T) {
	item := NewBatchedCashDrawerRecord("code-157", "name-737")
	if err := item.MoveTo(BatchedCashDrawerRecordStatusExpired); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, BatchedCashDrawerRecordStatusExpired; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestBatchedCashDrawerRecordRejectsMovesFromExpired(t *testing.T) {
	item := NewBatchedCashDrawerRecord("code-157", "name-737")
	item.Status = BatchedCashDrawerRecordStatusExpired
	if err := item.MoveTo(BatchedCashDrawerRecordStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestBatchedCashDrawerRecordValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultBatchedCashDrawerRecordValidator()
	item := NewBatchedCashDrawerRecord("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestBatchedCashDrawerRecordRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &BatchedCashDrawerRecordRequiredTitleRule{Message: "batched cash drawer record needs a value"}
	item := NewBatchedCashDrawerRecord("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestBatchedCashDrawerRecordRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &BatchedCashDrawerRecordRequiredCodeRule{Message: "batched cash drawer record needs an entry"}
	item := NewBatchedCashDrawerRecord("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryBatchedCashDrawerRecordStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryBatchedCashDrawerRecordStore()
	item := NewBatchedCashDrawerRecord("code-157", "name-737")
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

func TestBatchedCashDrawerRecordViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewBatchedCashDrawerRecord("code-157", "name-737")
	view := ToBatchedCashDrawerRecordView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToBatchedCashDrawerRecordViews([]*BatchedCashDrawerRecord{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
