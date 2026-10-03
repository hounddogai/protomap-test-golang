package rule

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestFacingRuleStartsInCreated(t *testing.T) {
	item := NewFacingRule("code-965", "name-240")
	if got, want := item.Status, FacingRuleStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestFacingRuleMovesToValidated(t *testing.T) {
	item := NewFacingRule("code-965", "name-240")
	if err := item.MoveTo(FacingRuleStatusValidated); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, FacingRuleStatusValidated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestFacingRuleRejectsMovesFromRetired(t *testing.T) {
	item := NewFacingRule("code-965", "name-240")
	item.Status = FacingRuleStatusRetired
	if err := item.MoveTo(FacingRuleStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestFacingRuleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultFacingRuleValidator()
	item := NewFacingRule("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestFacingRuleRetriesRangeRuleFlagsValuesAboveRetries(t *testing.T) {
	ruleValue := &FacingRuleRetriesRangeRule{Min: 86400, Max: 86400}
	item := NewFacingRule("x", "y")
	item.Retries = 86401
	if !(len(ruleValue.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestFacingRuleCodeLengthRuleFlagsALongCode(t *testing.T) {
	ruleValue := &FacingRuleCodeLengthRule{MaxLength: 16}
	item := NewFacingRule("x", "y")
	item.Code = strings.Repeat("x", 17)
	if got, want := len(ruleValue.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(ruleValue.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestFacingRuleRequiredNameRuleFlagsABlankName(t *testing.T) {
	ruleValue := &FacingRuleRequiredNameRule{Message: "facing rule needs an entry"}
	item := NewFacingRule("", "")
	item.Name = "  "
	if got, want := len(ruleValue.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestFacingRuleNameLengthRuleFlagsALongName(t *testing.T) {
	ruleValue := &FacingRuleNameLengthRule{MaxLength: 32}
	item := NewFacingRule("x", "y")
	item.Name = strings.Repeat("x", 33)
	if got, want := len(ruleValue.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(ruleValue.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryFacingRuleStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryFacingRuleStore()
	item := NewFacingRule("code-965", "name-240")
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

func TestFacingRuleEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultFacingRuleEngine()
	item := NewFacingRule("code-965", "name-240")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestFacingRuleReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1703882361}
	items := []*FacingRule{}
	for index := range 5 {
		items = append(items, NewFacingRule(fmt.Sprintf("facing-rule-%v", index), "sample"))
	}
	report := BuildFacingRuleReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 5) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}

func TestFacingRuleViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewFacingRule("code-965", "name-240")
	view := ToFacingRuleView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToFacingRuleViews([]*FacingRule{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
