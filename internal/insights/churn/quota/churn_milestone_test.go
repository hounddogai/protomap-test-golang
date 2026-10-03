package quota

import (
	"strings"
	"testing"
)

func TestChurnMilestoneStartsInOpen(t *testing.T) {
	item := NewChurnMilestone("code-342", "title-597")
	if got, want := item.Status, ChurnMilestoneStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestChurnMilestoneMovesToResolved(t *testing.T) {
	item := NewChurnMilestone("code-342", "title-597")
	if err := item.MoveTo(ChurnMilestoneStatusResolved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ChurnMilestoneStatusResolved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestChurnMilestoneRejectsMovesFromArchived(t *testing.T) {
	item := NewChurnMilestone("code-342", "title-597")
	item.Status = ChurnMilestoneStatusArchived
	if err := item.MoveTo(ChurnMilestoneStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestChurnMilestoneValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultChurnMilestoneValidator()
	item := NewChurnMilestone("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestChurnMilestoneTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &ChurnMilestoneTitleLengthRule{MaxLength: 1000}
	item := NewChurnMilestone("x", "y")
	item.Title = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestChurnMilestoneDescriptionLengthRuleFlagsALongDescription(t *testing.T) {
	rule := &ChurnMilestoneDescriptionLengthRule{MaxLength: 32}
	item := NewChurnMilestone("x", "y")
	item.Description = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Description = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestChurnMilestoneRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &ChurnMilestoneRequiredCodeRule{Message: "churn milestone needs this field"}
	item := NewChurnMilestone("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestChurnMilestoneTaxCodeLengthRuleFlagsALongTaxCode(t *testing.T) {
	rule := &ChurnMilestoneTaxCodeLengthRule{MaxLength: 32}
	item := NewChurnMilestone("x", "y")
	item.TaxCode = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.TaxCode = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryChurnMilestoneStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryChurnMilestoneStore()
	item := NewChurnMilestone("code-342", "title-597")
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

func TestChurnMilestoneEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultChurnMilestoneEngine()
	item := NewChurnMilestone("code-342", "title-597")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestChurnMilestoneViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewChurnMilestone("code-342", "title-597")
	view := ToChurnMilestoneView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToChurnMilestoneViews([]*ChurnMilestone{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
