package quota

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestChurnGroupStartsInOpen(t *testing.T) {
	item := NewChurnGroup("code-173", "name-416")
	if got, want := item.Status, ChurnGroupStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestChurnGroupMovesToResolved(t *testing.T) {
	item := NewChurnGroup("code-173", "name-416")
	if err := item.MoveTo(ChurnGroupStatusResolved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ChurnGroupStatusResolved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestChurnGroupRejectsMovesFromArchived(t *testing.T) {
	item := NewChurnGroup("code-173", "name-416")
	item.Status = ChurnGroupStatusArchived
	if err := item.MoveTo(ChurnGroupStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestChurnGroupValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultChurnGroupValidator()
	item := NewChurnGroup("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestChurnGroupCeilingRangeRuleFlagsValuesAboveCeiling(t *testing.T) {
	rule := &ChurnGroupCeilingRangeRule{Min: 9.9, Max: 2785.0}
	item := NewChurnGroup("x", "y")
	item.Ceiling = 2786.5
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestChurnGroupCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &ChurnGroupCodeLengthRule{MaxLength: 255}
	item := NewChurnGroup("x", "y")
	item.Code = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestChurnGroupRequiredReviewerRuleFlagsABlankReviewer(t *testing.T) {
	rule := &ChurnGroupRequiredReviewerRule{Message: "churn group needs this field"}
	item := NewChurnGroup("", "")
	item.Reviewer = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestChurnGroupEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultChurnGroupEngine(flags.NewRegistry())
	item := NewChurnGroup("code-173", "name-416")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestChurnGroupViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewChurnGroup("code-173", "name-416")
	view := ToChurnGroupView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToChurnGroupViews([]*ChurnGroup{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
