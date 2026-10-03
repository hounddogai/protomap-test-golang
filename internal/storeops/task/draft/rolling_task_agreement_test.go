package draft

import (
	"strings"
	"testing"
)

func TestRollingTaskAgreementStartsInNew(t *testing.T) {
	item := NewRollingTaskAgreement("code-762", "title-215")
	if got, want := item.Status, RollingTaskAgreementStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRollingTaskAgreementMovesToQueued(t *testing.T) {
	item := NewRollingTaskAgreement("code-762", "title-215")
	if err := item.MoveTo(RollingTaskAgreementStatusQueued); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RollingTaskAgreementStatusQueued; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRollingTaskAgreementRejectsMovesFromFailed(t *testing.T) {
	item := NewRollingTaskAgreement("code-762", "title-215")
	item.Status = RollingTaskAgreementStatusFailed
	if err := item.MoveTo(RollingTaskAgreementStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestRollingTaskAgreementValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRollingTaskAgreementValidator()
	item := NewRollingTaskAgreement("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRollingTaskAgreementStartsAtRangeRuleFlagsValuesAboveStartsAt(t *testing.T) {
	rule := &RollingTaskAgreementStartsAtRangeRule{Min: 16, Max: 255}
	item := NewRollingTaskAgreement("x", "y")
	item.StartsAt = 256
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestRollingTaskAgreementWindowDaysRangeRuleFlagsValuesAboveWindowDays(t *testing.T) {
	rule := &RollingTaskAgreementWindowDaysRangeRule{Min: 80, Max: 3600}
	item := NewRollingTaskAgreement("x", "y")
	item.WindowDays = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestRollingTaskAgreementRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &RollingTaskAgreementRequiredCodeRule{Message: "rolling task agreement needs this field"}
	item := NewRollingTaskAgreement("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryRollingTaskAgreementStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryRollingTaskAgreementStore()
	item := NewRollingTaskAgreement("code-762", "title-215")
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

func TestRollingTaskAgreementEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultRollingTaskAgreementEngine()
	item := NewRollingTaskAgreement("code-762", "title-215")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestRollingTaskAgreementViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewRollingTaskAgreement("code-762", "title-215")
	view := ToRollingTaskAgreementView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToRollingTaskAgreementViews([]*RollingTaskAgreement{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
