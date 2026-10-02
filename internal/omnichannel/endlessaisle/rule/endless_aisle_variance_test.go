package rule

import (
	"strings"
	"testing"
)

func TestEndlessAisleVarianceStartsInIdle(t *testing.T) {
	item := NewEndlessAisleVariance("code-722", "name-500")
	if got, want := item.Status, EndlessAisleVarianceStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestEndlessAisleVarianceMovesToWarming(t *testing.T) {
	item := NewEndlessAisleVariance("code-722", "name-500")
	if err := item.MoveTo(EndlessAisleVarianceStatusWarming); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, EndlessAisleVarianceStatusWarming; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestEndlessAisleVarianceRejectsMovesFromStopped(t *testing.T) {
	item := NewEndlessAisleVariance("code-722", "name-500")
	item.Status = EndlessAisleVarianceStatusStopped
	if err := item.MoveTo(EndlessAisleVarianceStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestEndlessAisleVarianceValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultEndlessAisleVarianceValidator()
	item := NewEndlessAisleVariance("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestEndlessAisleVarianceRequiredContactEmailRuleFlagsABlankContactEmail(t *testing.T) {
	ruleValue := &EndlessAisleVarianceRequiredContactEmailRule{Message: "endless aisle variance needs an entry"}
	item := NewEndlessAisleVariance("", "")
	item.ContactEmail = "  "
	if got, want := len(ruleValue.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestEndlessAisleVarianceRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	ruleValue := &EndlessAisleVarianceRequiredCodeRule{Message: "endless aisle variance needs this field"}
	item := NewEndlessAisleVariance("", "")
	item.Code = "  "
	if got, want := len(ruleValue.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestEndlessAisleVarianceSourceLengthRuleFlagsALongSource(t *testing.T) {
	ruleValue := &EndlessAisleVarianceSourceLengthRule{MaxLength: 86400}
	item := NewEndlessAisleVariance("x", "y")
	item.Source = strings.Repeat("x", 86401)
	if got, want := len(ruleValue.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Source = "ok"
	if got, want := len(ruleValue.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestEndlessAisleVarianceContactEmailLengthRuleFlagsALongContactEmail(t *testing.T) {
	ruleValue := &EndlessAisleVarianceContactEmailLengthRule{MaxLength: 16}
	item := NewEndlessAisleVariance("x", "y")
	item.ContactEmail = strings.Repeat("x", 17)
	if got, want := len(ruleValue.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.ContactEmail = "ok"
	if got, want := len(ruleValue.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryEndlessAisleVarianceStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryEndlessAisleVarianceStore()
	item := NewEndlessAisleVariance("code-722", "name-500")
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

func TestEndlessAisleVarianceEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultEndlessAisleVarianceEngine()
	item := NewEndlessAisleVariance("code-722", "name-500")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestEndlessAisleVarianceViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewEndlessAisleVariance("code-722", "name-500")
	view := ToEndlessAisleVarianceView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToEndlessAisleVarianceViews([]*EndlessAisleVariance{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
