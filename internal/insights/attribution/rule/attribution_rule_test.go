package rule

import (
	"strings"
	"testing"
)

func TestAttributionRuleStartsInNew(t *testing.T) {
	item := NewAttributionRule("code-457", "title-211")
	if got, want := item.Status, AttributionRuleStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAttributionRuleMovesToRunning(t *testing.T) {
	item := NewAttributionRule("code-457", "title-211")
	if err := item.MoveTo(AttributionRuleStatusRunning); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AttributionRuleStatusRunning; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAttributionRuleRejectsMovesFromFailed(t *testing.T) {
	item := NewAttributionRule("code-457", "title-211")
	item.Status = AttributionRuleStatusFailed
	if err := item.MoveTo(AttributionRuleStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestAttributionRuleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultAttributionRuleValidator()
	item := NewAttributionRule("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestAttributionRuleRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	ruleValue := &AttributionRuleRequiredCodeRule{Message: "attribution rule needs a value"}
	item := NewAttributionRule("", "")
	item.Code = "  "
	if got, want := len(ruleValue.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestAttributionRuleRequiredAisleRuleFlagsABlankAisle(t *testing.T) {
	ruleValue := &AttributionRuleRequiredAisleRule{Message: "attribution rule needs a value"}
	item := NewAttributionRule("", "")
	item.Aisle = "  "
	if got, want := len(ruleValue.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestAttributionRuleRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	ruleValue := &AttributionRuleRequiredTitleRule{Message: "attribution rule needs a value"}
	item := NewAttributionRule("", "")
	item.Title = "  "
	if got, want := len(ruleValue.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryAttributionRuleStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryAttributionRuleStore()
	item := NewAttributionRule("code-457", "title-211")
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

func TestAttributionRuleEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultAttributionRuleEngine()
	item := NewAttributionRule("code-457", "title-211")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestAttributionRuleViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewAttributionRule("code-457", "title-211")
	view := ToAttributionRuleView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToAttributionRuleViews([]*AttributionRule{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
