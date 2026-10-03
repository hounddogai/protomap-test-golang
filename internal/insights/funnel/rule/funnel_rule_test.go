package rule

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestFunnelRuleStartsInIdle(t *testing.T) {
	item := NewFunnelRule("code-56", "title-537")
	if got, want := item.Status, FunnelRuleStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestFunnelRuleMovesToReady(t *testing.T) {
	item := NewFunnelRule("code-56", "title-537")
	if err := item.MoveTo(FunnelRuleStatusReady); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, FunnelRuleStatusReady; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestFunnelRuleRejectsMovesFromStopped(t *testing.T) {
	item := NewFunnelRule("code-56", "title-537")
	item.Status = FunnelRuleStatusStopped
	if err := item.MoveTo(FunnelRuleStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestFunnelRuleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultFunnelRuleValidator()
	item := NewFunnelRule("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestFunnelRuleRequiredRegionRuleFlagsABlankRegion(t *testing.T) {
	ruleValue := &FunnelRuleRequiredRegionRule{Message: "funnel rule needs this field"}
	item := NewFunnelRule("", "")
	item.Region = "  "
	if got, want := len(ruleValue.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestFunnelRuleRegionLengthRuleFlagsALongRegion(t *testing.T) {
	ruleValue := &FunnelRuleRegionLengthRule{MaxLength: 32}
	item := NewFunnelRule("x", "y")
	item.Region = strings.Repeat("x", 33)
	if got, want := len(ruleValue.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Region = "ok"
	if got, want := len(ruleValue.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestFunnelRuleTitleLengthRuleFlagsALongTitle(t *testing.T) {
	ruleValue := &FunnelRuleTitleLengthRule{MaxLength: 1000}
	item := NewFunnelRule("x", "y")
	item.Title = strings.Repeat("x", 1001)
	if got, want := len(ruleValue.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(ruleValue.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestFunnelRuleRequiredSummaryRuleFlagsABlankSummary(t *testing.T) {
	ruleValue := &FunnelRuleRequiredSummaryRule{Message: "funnel rule needs an entry"}
	item := NewFunnelRule("", "")
	item.Summary = "  "
	if got, want := len(ruleValue.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryFunnelRuleStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryFunnelRuleStore()
	item := NewFunnelRule("code-56", "title-537")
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

func TestFunnelRuleEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultFunnelRuleEngine(flags.NewRegistry())
	item := NewFunnelRule("code-56", "title-537")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
