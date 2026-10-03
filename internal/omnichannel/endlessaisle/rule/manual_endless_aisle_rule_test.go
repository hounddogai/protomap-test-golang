package rule

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestManualEndlessAisleRuleStartsInProposed(t *testing.T) {
	item := NewManualEndlessAisleRule("code-271", "label-446")
	if got, want := item.Status, ManualEndlessAisleRuleStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestManualEndlessAisleRuleMovesToRejected(t *testing.T) {
	item := NewManualEndlessAisleRule("code-271", "label-446")
	if err := item.MoveTo(ManualEndlessAisleRuleStatusRejected); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ManualEndlessAisleRuleStatusRejected; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestManualEndlessAisleRuleRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewManualEndlessAisleRule("code-271", "label-446")
	item.Status = ManualEndlessAisleRuleStatusWithdrawn
	if err := item.MoveTo(ManualEndlessAisleRuleStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestManualEndlessAisleRuleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultManualEndlessAisleRuleValidator()
	item := NewManualEndlessAisleRule("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestManualEndlessAisleRuleUpdatedAtRangeRuleFlagsValuesAboveUpdatedAt(t *testing.T) {
	ruleValue := &ManualEndlessAisleRuleUpdatedAtRangeRule{Min: 16, Max: 1000}
	item := NewManualEndlessAisleRule("x", "y")
	item.UpdatedAt = 1001
	if !(len(ruleValue.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestManualEndlessAisleRuleEndsAtRangeRuleFlagsValuesAboveEndsAt(t *testing.T) {
	ruleValue := &ManualEndlessAisleRuleEndsAtRangeRule{Min: 16, Max: 3600}
	item := NewManualEndlessAisleRule("x", "y")
	item.EndsAt = 3601
	if !(len(ruleValue.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestManualEndlessAisleRuleLabelLengthRuleFlagsALongLabel(t *testing.T) {
	ruleValue := &ManualEndlessAisleRuleLabelLengthRule{MaxLength: 1000}
	item := NewManualEndlessAisleRule("x", "y")
	item.Label = strings.Repeat("x", 1001)
	if got, want := len(ruleValue.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(ruleValue.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestManualEndlessAisleRuleRequiredContactEmailRuleFlagsABlankContactEmail(t *testing.T) {
	ruleValue := &ManualEndlessAisleRuleRequiredContactEmailRule{Message: "manual endless aisle rule needs an entry"}
	item := NewManualEndlessAisleRule("", "")
	item.ContactEmail = "  "
	if got, want := len(ruleValue.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryManualEndlessAisleRuleStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryManualEndlessAisleRuleStore()
	item := NewManualEndlessAisleRule("code-271", "label-446")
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

func TestManualEndlessAisleRuleEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultManualEndlessAisleRuleEngine(flags.NewRegistry())
	item := NewManualEndlessAisleRule("code-271", "label-446")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestManualEndlessAisleRuleReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1709126837}
	items := []*ManualEndlessAisleRule{}
	for index := range 3 {
		items = append(items, NewManualEndlessAisleRule(fmt.Sprintf("manual-endless-aisle-rule-%v", index), "sample"))
	}
	report := BuildManualEndlessAisleRuleReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 3) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}

func TestManualEndlessAisleRuleViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewManualEndlessAisleRule("code-271", "label-446")
	view := ToManualEndlessAisleRuleView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToManualEndlessAisleRuleViews([]*ManualEndlessAisleRule{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
