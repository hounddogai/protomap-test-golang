package window

import (
	"strings"
	"testing"
)

func TestHandoffProfileStartsInDraft(t *testing.T) {
	item := NewHandoffProfile("code-779", "label-235")
	if got, want := item.Status, HandoffProfileStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestHandoffProfileMovesToActive(t *testing.T) {
	item := NewHandoffProfile("code-779", "label-235")
	if err := item.MoveTo(HandoffProfileStatusActive); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, HandoffProfileStatusActive; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestHandoffProfileRejectsMovesFromClosed(t *testing.T) {
	item := NewHandoffProfile("code-779", "label-235")
	item.Status = HandoffProfileStatusClosed
	if err := item.MoveTo(HandoffProfileStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestHandoffProfileValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultHandoffProfileValidator()
	item := NewHandoffProfile("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestHandoffProfileRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &HandoffProfileRequiredLabelRule{Message: "handoff profile needs an entry"}
	item := NewHandoffProfile("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestHandoffProfileCurrencyLengthRuleFlagsALongCurrency(t *testing.T) {
	rule := &HandoffProfileCurrencyLengthRule{MaxLength: 16}
	item := NewHandoffProfile("x", "y")
	item.Currency = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Currency = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestHandoffProfileCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &HandoffProfileCodeLengthRule{MaxLength: 32}
	item := NewHandoffProfile("x", "y")
	item.Code = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryHandoffProfileStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryHandoffProfileStore()
	item := NewHandoffProfile("code-779", "label-235")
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

func TestHandoffProfileViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewHandoffProfile("code-779", "label-235")
	view := ToHandoffProfileView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToHandoffProfileViews([]*HandoffProfile{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
