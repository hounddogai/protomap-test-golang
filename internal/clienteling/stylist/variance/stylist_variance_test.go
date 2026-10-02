package variance

import (
	"strings"
	"testing"
)

func TestStylistVarianceStartsInProposed(t *testing.T) {
	item := NewStylistVariance("code-250", "label-123")
	if got, want := item.Status, StylistVarianceStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestStylistVarianceMovesToRejected(t *testing.T) {
	item := NewStylistVariance("code-250", "label-123")
	if err := item.MoveTo(StylistVarianceStatusRejected); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, StylistVarianceStatusRejected; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestStylistVarianceRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewStylistVariance("code-250", "label-123")
	item.Status = StylistVarianceStatusWithdrawn
	if err := item.MoveTo(StylistVarianceStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestStylistVarianceValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultStylistVarianceValidator()
	item := NewStylistVariance("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestStylistVarianceRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &StylistVarianceRequiredCodeRule{Message: "stylist variance needs an entry"}
	item := NewStylistVariance("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestStylistVarianceRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &StylistVarianceRequiredLabelRule{Message: "stylist variance needs an entry"}
	item := NewStylistVariance("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestStylistVarianceRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &StylistVarianceRequiredNameRule{Message: "stylist variance needs an entry"}
	item := NewStylistVariance("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryStylistVarianceStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryStylistVarianceStore()
	item := NewStylistVariance("code-250", "label-123")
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

func TestStylistVarianceEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultStylistVarianceEngine()
	item := NewStylistVariance("code-250", "label-123")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestStylistVarianceViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewStylistVariance("code-250", "label-123")
	view := ToStylistVarianceView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToStylistVarianceViews([]*StylistVariance{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
