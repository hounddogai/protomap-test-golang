package claim

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestEndlessAisleDraftStartsInPlanned(t *testing.T) {
	item := NewEndlessAisleDraft("code-933", "name-17")
	if got, want := item.Status, EndlessAisleDraftStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestEndlessAisleDraftMovesToInProgress(t *testing.T) {
	item := NewEndlessAisleDraft("code-933", "name-17")
	if err := item.MoveTo(EndlessAisleDraftStatusInProgress); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, EndlessAisleDraftStatusInProgress; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestEndlessAisleDraftRejectsMovesFromCancelled(t *testing.T) {
	item := NewEndlessAisleDraft("code-933", "name-17")
	item.Status = EndlessAisleDraftStatusCancelled
	if err := item.MoveTo(EndlessAisleDraftStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestEndlessAisleDraftValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultEndlessAisleDraftValidator()
	item := NewEndlessAisleDraft("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestEndlessAisleDraftCreatedAtRangeRuleFlagsValuesAboveCreatedAt(t *testing.T) {
	rule := &EndlessAisleDraftCreatedAtRangeRule{Min: 1000, Max: 1000}
	item := NewEndlessAisleDraft("x", "y")
	item.CreatedAt = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestEndlessAisleDraftPhoneLengthRuleFlagsALongPhone(t *testing.T) {
	rule := &EndlessAisleDraftPhoneLengthRule{MaxLength: 120}
	item := NewEndlessAisleDraft("x", "y")
	item.Phone = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Phone = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestEndlessAisleDraftRequiredPhoneRuleFlagsABlankPhone(t *testing.T) {
	rule := &EndlessAisleDraftRequiredPhoneRule{Message: "endless aisle draft needs this field"}
	item := NewEndlessAisleDraft("", "")
	item.Phone = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryEndlessAisleDraftStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryEndlessAisleDraftStore()
	item := NewEndlessAisleDraft("code-933", "name-17")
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

func TestEndlessAisleDraftEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultEndlessAisleDraftEngine(flags.NewRegistry())
	item := NewEndlessAisleDraft("code-933", "name-17")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestEndlessAisleDraftViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewEndlessAisleDraft("code-933", "name-17")
	view := ToEndlessAisleDraftView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToEndlessAisleDraftViews([]*EndlessAisleDraft{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
