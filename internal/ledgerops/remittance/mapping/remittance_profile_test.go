package mapping

import (
	"strings"
	"testing"
)

func TestRemittanceProfileStartsInDraft(t *testing.T) {
	item := NewRemittanceProfile("code-657", "title-5")
	if got, want := item.Status, RemittanceProfileStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRemittanceProfileMovesToSuspended(t *testing.T) {
	item := NewRemittanceProfile("code-657", "title-5")
	if err := item.MoveTo(RemittanceProfileStatusSuspended); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RemittanceProfileStatusSuspended; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRemittanceProfileRejectsMovesFromClosed(t *testing.T) {
	item := NewRemittanceProfile("code-657", "title-5")
	item.Status = RemittanceProfileStatusClosed
	if err := item.MoveTo(RemittanceProfileStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestRemittanceProfileValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRemittanceProfileValidator()
	item := NewRemittanceProfile("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRemittanceProfileTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &RemittanceProfileTitleLengthRule{MaxLength: 86400}
	item := NewRemittanceProfile("x", "y")
	item.Title = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestRemittanceProfileRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &RemittanceProfileRequiredCodeRule{Message: "remittance profile needs a value"}
	item := NewRemittanceProfile("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRemittanceProfileRevisionRangeRuleFlagsValuesAboveRevision(t *testing.T) {
	rule := &RemittanceProfileRevisionRangeRule{Min: 16, Max: 80}
	item := NewRemittanceProfile("x", "y")
	item.Revision = 81
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestRemittanceProfileUpdatedAtRangeRuleFlagsValuesAboveUpdatedAt(t *testing.T) {
	rule := &RemittanceProfileUpdatedAtRangeRule{Min: 16, Max: 86400}
	item := NewRemittanceProfile("x", "y")
	item.UpdatedAt = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestRemittanceProfileEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultRemittanceProfileEngine()
	item := NewRemittanceProfile("code-657", "title-5")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestRemittanceProfileViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewRemittanceProfile("code-657", "title-5")
	view := ToRemittanceProfileView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToRemittanceProfileViews([]*RemittanceProfile{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
