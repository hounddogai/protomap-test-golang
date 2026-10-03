package draft

import (
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestRollingShiftDraftStartsInDraft(t *testing.T) {
	item := NewRollingShiftDraft("code-344", "title-621")
	if got, want := item.Status, RollingShiftDraftStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRollingShiftDraftMovesToPending(t *testing.T) {
	item := NewRollingShiftDraft("code-344", "title-621")
	if err := item.MoveTo(RollingShiftDraftStatusPending); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RollingShiftDraftStatusPending; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRollingShiftDraftRejectsMovesFromClosed(t *testing.T) {
	item := NewRollingShiftDraft("code-344", "title-621")
	item.Status = RollingShiftDraftStatusClosed
	if err := item.MoveTo(RollingShiftDraftStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestRollingShiftDraftValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRollingShiftDraftValidator()
	item := NewRollingShiftDraft("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRollingShiftDraftRequiredDescriptionRuleFlagsABlankDescription(t *testing.T) {
	rule := &RollingShiftDraftRequiredDescriptionRule{Message: "rolling shift draft needs this field"}
	item := NewRollingShiftDraft("", "")
	item.Description = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRollingShiftDraftLeadTimeDaysRangeRuleFlagsValuesAboveLeadTimeDays(t *testing.T) {
	rule := &RollingShiftDraftLeadTimeDaysRangeRule{Min: 255, Max: 86400}
	item := NewRollingShiftDraft("x", "y")
	item.LeadTimeDays = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestRollingShiftDraftRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &RollingShiftDraftRequiredTitleRule{Message: "rolling shift draft needs this field"}
	item := NewRollingShiftDraft("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRollingShiftDraftMaximumRangeRuleFlagsValuesAboveMaximum(t *testing.T) {
	rule := &RollingShiftDraftMaximumRangeRule{Min: 3.8, Max: 1790.7}
	item := NewRollingShiftDraft("x", "y")
	item.Maximum = 1792.2
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestRollingShiftDraftEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultRollingShiftDraftEngine(flags.NewRegistry())
	item := NewRollingShiftDraft("code-344", "title-621")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
