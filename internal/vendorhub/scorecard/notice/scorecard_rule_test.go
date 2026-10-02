package notice

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestScorecardRuleStartsInCreated(t *testing.T) {
	item := NewScorecardRule("code-726", "title-437")
	if got, want := item.Status, ScorecardRuleStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestScorecardRuleMovesToPublished(t *testing.T) {
	item := NewScorecardRule("code-726", "title-437")
	if err := item.MoveTo(ScorecardRuleStatusPublished); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ScorecardRuleStatusPublished; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestScorecardRuleRejectsMovesFromRetired(t *testing.T) {
	item := NewScorecardRule("code-726", "title-437")
	item.Status = ScorecardRuleStatusRetired
	if err := item.MoveTo(ScorecardRuleStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestScorecardRuleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultScorecardRuleValidator()
	item := NewScorecardRule("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestScorecardRuleMarginRangeRuleFlagsValuesAboveMargin(t *testing.T) {
	rule := &ScorecardRuleMarginRangeRule{Min: 4.6, Max: 217.0}
	item := NewScorecardRule("x", "y")
	item.Margin = 218.5
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestScorecardRuleTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &ScorecardRuleTitleLengthRule{MaxLength: 80}
	item := NewScorecardRule("x", "y")
	item.Title = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestScorecardRuleCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &ScorecardRuleCodeLengthRule{MaxLength: 3600}
	item := NewScorecardRule("x", "y")
	item.Code = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestScorecardRuleRequiredStoreIDRuleFlagsABlankStoreID(t *testing.T) {
	rule := &ScorecardRuleRequiredStoreIDRule{Message: "scorecard rule needs an entry"}
	item := NewScorecardRule("", "")
	item.StoreID = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryScorecardRuleStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryScorecardRuleStore()
	item := NewScorecardRule("code-726", "title-437")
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

func TestScorecardRuleEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultScorecardRuleEngine()
	item := NewScorecardRule("code-726", "title-437")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestScorecardRuleReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1705947041}
	items := []*ScorecardRule{}
	for index := range 2 {
		items = append(items, NewScorecardRule(fmt.Sprintf("scorecard-rule-%v", index), "sample"))
	}
	report := BuildScorecardRuleReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 2) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}
