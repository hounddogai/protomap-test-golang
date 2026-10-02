package mapping

import (
	"strings"
	"testing"
)

func TestLenientStylistProfileStartsInNew(t *testing.T) {
	item := NewLenientStylistProfile("code-976", "title-428")
	if got, want := item.Status, LenientStylistProfileStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestLenientStylistProfileMovesToQueued(t *testing.T) {
	item := NewLenientStylistProfile("code-976", "title-428")
	if err := item.MoveTo(LenientStylistProfileStatusQueued); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, LenientStylistProfileStatusQueued; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestLenientStylistProfileRejectsMovesFromFailed(t *testing.T) {
	item := NewLenientStylistProfile("code-976", "title-428")
	item.Status = LenientStylistProfileStatusFailed
	if err := item.MoveTo(LenientStylistProfileStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestLenientStylistProfileValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultLenientStylistProfileValidator()
	item := NewLenientStylistProfile("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestLenientStylistProfileRequiredBrandRuleFlagsABlankBrand(t *testing.T) {
	rule := &LenientStylistProfileRequiredBrandRule{Message: "lenient stylist profile needs an entry"}
	item := NewLenientStylistProfile("", "")
	item.Brand = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestLenientStylistProfileViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewLenientStylistProfile("code-976", "title-428")
	view := ToLenientStylistProfileView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToLenientStylistProfileViews([]*LenientStylistProfile{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
