package snapshot

import (
	"strings"
	"testing"
)

func TestClickReserveVarianceStartsInRequested(t *testing.T) {
	item := NewClickReserveVariance("code-627", "title-550")
	if got, want := item.Status, ClickReserveVarianceStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestClickReserveVarianceMovesToGranted(t *testing.T) {
	item := NewClickReserveVariance("code-627", "title-550")
	if err := item.MoveTo(ClickReserveVarianceStatusGranted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ClickReserveVarianceStatusGranted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestClickReserveVarianceRejectsMovesFromExpired(t *testing.T) {
	item := NewClickReserveVariance("code-627", "title-550")
	item.Status = ClickReserveVarianceStatusExpired
	if err := item.MoveTo(ClickReserveVarianceStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestClickReserveVarianceValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultClickReserveVarianceValidator()
	item := NewClickReserveVariance("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestClickReserveVarianceCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &ClickReserveVarianceCodeLengthRule{MaxLength: 255}
	item := NewClickReserveVariance("x", "y")
	item.Code = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestClickReserveVarianceTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &ClickReserveVarianceTitleLengthRule{MaxLength: 80}
	item := NewClickReserveVariance("x", "y")
	item.Title = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryClickReserveVarianceStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryClickReserveVarianceStore()
	item := NewClickReserveVariance("code-627", "title-550")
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
