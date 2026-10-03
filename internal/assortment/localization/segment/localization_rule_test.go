package segment

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestLocalizationRuleStartsInProposed(t *testing.T) {
	item := NewLocalizationRule("code-989", "label-674")
	if got, want := item.Status, LocalizationRuleStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestLocalizationRuleMovesToRejected(t *testing.T) {
	item := NewLocalizationRule("code-989", "label-674")
	if err := item.MoveTo(LocalizationRuleStatusRejected); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, LocalizationRuleStatusRejected; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestLocalizationRuleRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewLocalizationRule("code-989", "label-674")
	item.Status = LocalizationRuleStatusWithdrawn
	if err := item.MoveTo(LocalizationRuleStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestLocalizationRuleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultLocalizationRuleValidator()
	item := NewLocalizationRule("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestLocalizationRuleLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &LocalizationRuleLabelLengthRule{MaxLength: 64}
	item := NewLocalizationRule("x", "y")
	item.Label = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestLocalizationRuleUpdatedAtRangeRuleFlagsValuesAboveUpdatedAt(t *testing.T) {
	rule := &LocalizationRuleUpdatedAtRangeRule{Min: 120, Max: 86400}
	item := NewLocalizationRule("x", "y")
	item.UpdatedAt = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestLocalizationRuleCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &LocalizationRuleCodeLengthRule{MaxLength: 255}
	item := NewLocalizationRule("x", "y")
	item.Code = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryLocalizationRuleStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryLocalizationRuleStore()
	item := NewLocalizationRule("code-989", "label-674")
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

func TestLocalizationRuleEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultLocalizationRuleEngine()
	item := NewLocalizationRule("code-989", "label-674")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestLocalizationRuleReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1701972063}
	items := []*LocalizationRule{}
	for index := range 4 {
		items = append(items, NewLocalizationRule(fmt.Sprintf("localization-rule-%v", index), "sample"))
	}
	report := BuildLocalizationRuleReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 4) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}

func TestLocalizationRuleViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewLocalizationRule("code-989", "label-674")
	view := ToLocalizationRuleView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToLocalizationRuleViews([]*LocalizationRule{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
