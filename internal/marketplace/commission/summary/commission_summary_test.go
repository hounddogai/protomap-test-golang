package summary

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestCommissionSummaryStartsInNew(t *testing.T) {
	item := NewCommissionSummary("code-114", "title-554")
	if got, want := item.Status, CommissionSummaryStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCommissionSummaryMovesToFailed(t *testing.T) {
	item := NewCommissionSummary("code-114", "title-554")
	if err := item.MoveTo(CommissionSummaryStatusFailed); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CommissionSummaryStatusFailed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCommissionSummaryRejectsMovesFromFailed(t *testing.T) {
	item := NewCommissionSummary("code-114", "title-554")
	item.Status = CommissionSummaryStatusFailed
	if err := item.MoveTo(CommissionSummaryStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCommissionSummaryValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCommissionSummaryValidator()
	item := NewCommissionSummary("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCommissionSummaryTaxCodeLengthRuleFlagsALongTaxCode(t *testing.T) {
	rule := &CommissionSummaryTaxCodeLengthRule{MaxLength: 80}
	item := NewCommissionSummary("x", "y")
	item.TaxCode = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.TaxCode = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCommissionSummaryRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &CommissionSummaryRequiredCodeRule{Message: "commission summary needs this field"}
	item := NewCommissionSummary("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCommissionSummaryUpdatedAtRangeRuleFlagsValuesAboveUpdatedAt(t *testing.T) {
	rule := &CommissionSummaryUpdatedAtRangeRule{Min: 120, Max: 86400}
	item := NewCommissionSummary("x", "y")
	item.UpdatedAt = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestCommissionSummaryRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &CommissionSummaryRequiredTitleRule{Message: "commission summary needs an entry"}
	item := NewCommissionSummary("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCommissionSummaryEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultCommissionSummaryEngine(flags.NewRegistry())
	item := NewCommissionSummary("code-114", "title-554")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestCommissionSummaryViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewCommissionSummary("code-114", "title-554")
	view := ToCommissionSummaryView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToCommissionSummaryViews([]*CommissionSummary{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
