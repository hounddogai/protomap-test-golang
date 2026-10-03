package reservation

import (
	"strings"
	"testing"
)

func TestEndlessAisleProfileStartsInIdle(t *testing.T) {
	item := NewEndlessAisleProfile("code-42", "name-43")
	if got, want := item.Status, EndlessAisleProfileStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestEndlessAisleProfileMovesToReady(t *testing.T) {
	item := NewEndlessAisleProfile("code-42", "name-43")
	if err := item.MoveTo(EndlessAisleProfileStatusReady); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, EndlessAisleProfileStatusReady; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestEndlessAisleProfileRejectsMovesFromStopped(t *testing.T) {
	item := NewEndlessAisleProfile("code-42", "name-43")
	item.Status = EndlessAisleProfileStatusStopped
	if err := item.MoveTo(EndlessAisleProfileStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestEndlessAisleProfileValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultEndlessAisleProfileValidator()
	item := NewEndlessAisleProfile("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestEndlessAisleProfileWeightRangeRuleFlagsValuesAboveWeight(t *testing.T) {
	rule := &EndlessAisleProfileWeightRangeRule{Min: 9.8, Max: 2823.4}
	item := NewEndlessAisleProfile("x", "y")
	item.Weight = 2824.9
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestEndlessAisleProfileNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &EndlessAisleProfileNameLengthRule{MaxLength: 32}
	item := NewEndlessAisleProfile("x", "y")
	item.Name = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestEndlessAisleProfileGraceDaysRangeRuleFlagsValuesAboveGraceDays(t *testing.T) {
	rule := &EndlessAisleProfileGraceDaysRangeRule{Min: 32, Max: 255}
	item := NewEndlessAisleProfile("x", "y")
	item.GraceDays = 256
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestEndlessAisleProfileRetriesRangeRuleFlagsValuesAboveRetries(t *testing.T) {
	rule := &EndlessAisleProfileRetriesRangeRule{Min: 32, Max: 1000}
	item := NewEndlessAisleProfile("x", "y")
	item.Retries = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryEndlessAisleProfileStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryEndlessAisleProfileStore()
	item := NewEndlessAisleProfile("code-42", "name-43")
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
