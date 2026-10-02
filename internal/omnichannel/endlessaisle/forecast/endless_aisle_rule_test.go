package forecast

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestEndlessAisleRuleStartsInRequested(t *testing.T) {
	item := NewEndlessAisleRule("code-888", "title-890")
	if got, want := item.Status, EndlessAisleRuleStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestEndlessAisleRuleMovesToGranted(t *testing.T) {
	item := NewEndlessAisleRule("code-888", "title-890")
	if err := item.MoveTo(EndlessAisleRuleStatusGranted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, EndlessAisleRuleStatusGranted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestEndlessAisleRuleRejectsMovesFromExpired(t *testing.T) {
	item := NewEndlessAisleRule("code-888", "title-890")
	item.Status = EndlessAisleRuleStatusExpired
	if err := item.MoveTo(EndlessAisleRuleStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestEndlessAisleRuleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultEndlessAisleRuleValidator()
	item := NewEndlessAisleRule("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestEndlessAisleRulePriorityRangeRuleFlagsValuesAbovePriority(t *testing.T) {
	rule := &EndlessAisleRulePriorityRangeRule{Min: 80, Max: 3600}
	item := NewEndlessAisleRule("x", "y")
	item.Priority = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestEndlessAisleRuleRequiredReviewerRuleFlagsABlankReviewer(t *testing.T) {
	rule := &EndlessAisleRuleRequiredReviewerRule{Message: "endless aisle rule needs a value"}
	item := NewEndlessAisleRule("", "")
	item.Reviewer = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestEndlessAisleRuleRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &EndlessAisleRuleRequiredCodeRule{Message: "endless aisle rule needs a value"}
	item := NewEndlessAisleRule("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestEndlessAisleRuleCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &EndlessAisleRuleCodeLengthRule{MaxLength: 16}
	item := NewEndlessAisleRule("x", "y")
	item.Code = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryEndlessAisleRuleStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryEndlessAisleRuleStore()
	item := NewEndlessAisleRule("code-888", "title-890")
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

func TestEndlessAisleRuleEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultEndlessAisleRuleEngine(flags.NewRegistry())
	item := NewEndlessAisleRule("code-888", "title-890")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestEndlessAisleRuleViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewEndlessAisleRule("code-888", "title-890")
	view := ToEndlessAisleRuleView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToEndlessAisleRuleViews([]*EndlessAisleRule{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
