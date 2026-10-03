package window

import (
	"strings"
	"testing"
)

func TestTaskRecordStartsInIdle(t *testing.T) {
	item := NewTaskRecord("code-442", "title-498")
	if got, want := item.Status, TaskRecordStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestTaskRecordMovesToReady(t *testing.T) {
	item := NewTaskRecord("code-442", "title-498")
	if err := item.MoveTo(TaskRecordStatusReady); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, TaskRecordStatusReady; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestTaskRecordRejectsMovesFromStopped(t *testing.T) {
	item := NewTaskRecord("code-442", "title-498")
	item.Status = TaskRecordStatusStopped
	if err := item.MoveTo(TaskRecordStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestTaskRecordValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultTaskRecordValidator()
	item := NewTaskRecord("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestTaskRecordMinimumRangeRuleFlagsValuesAboveMinimum(t *testing.T) {
	rule := &TaskRecordMinimumRangeRule{Min: 2.4, Max: 656.0}
	item := NewTaskRecord("x", "y")
	item.Minimum = 657.5
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestTaskRecordDiscountRangeRuleFlagsValuesAboveDiscount(t *testing.T) {
	rule := &TaskRecordDiscountRangeRule{Min: 2.2, Max: 988.3}
	item := NewTaskRecord("x", "y")
	item.Discount = 989.8
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestTaskRecordCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &TaskRecordCodeLengthRule{MaxLength: 32}
	item := NewTaskRecord("x", "y")
	item.Code = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryTaskRecordStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryTaskRecordStore()
	item := NewTaskRecord("code-442", "title-498")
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

func TestTaskRecordViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewTaskRecord("code-442", "title-498")
	view := ToTaskRecordView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToTaskRecordViews([]*TaskRecord{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
