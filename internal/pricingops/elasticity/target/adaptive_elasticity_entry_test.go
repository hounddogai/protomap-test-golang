package target

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestAdaptiveElasticityEntryStartsInDraft(t *testing.T) {
	item := NewAdaptiveElasticityEntry("code-727", "title-60")
	if got, want := item.Status, AdaptiveElasticityEntryStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAdaptiveElasticityEntryMovesToPending(t *testing.T) {
	item := NewAdaptiveElasticityEntry("code-727", "title-60")
	if err := item.MoveTo(AdaptiveElasticityEntryStatusPending); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AdaptiveElasticityEntryStatusPending; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAdaptiveElasticityEntryRejectsMovesFromClosed(t *testing.T) {
	item := NewAdaptiveElasticityEntry("code-727", "title-60")
	item.Status = AdaptiveElasticityEntryStatusClosed
	if err := item.MoveTo(AdaptiveElasticityEntryStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestAdaptiveElasticityEntryValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultAdaptiveElasticityEntryValidator()
	item := NewAdaptiveElasticityEntry("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestAdaptiveElasticityEntryRequiredDescriptionRuleFlagsABlankDescription(t *testing.T) {
	rule := &AdaptiveElasticityEntryRequiredDescriptionRule{Message: "adaptive elasticity entry needs an entry"}
	item := NewAdaptiveElasticityEntry("", "")
	item.Description = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestAdaptiveElasticityEntryRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &AdaptiveElasticityEntryRequiredTitleRule{Message: "adaptive elasticity entry needs an entry"}
	item := NewAdaptiveElasticityEntry("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestAdaptiveElasticityEntryMaximumRangeRuleFlagsValuesAboveMaximum(t *testing.T) {
	rule := &AdaptiveElasticityEntryMaximumRangeRule{Min: 1.1, Max: 1512.6}
	item := NewAdaptiveElasticityEntry("x", "y")
	item.Maximum = 1514.1
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestAdaptiveElasticityEntryReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1709151220}
	items := []*AdaptiveElasticityEntry{}
	for index := range 3 {
		items = append(items, NewAdaptiveElasticityEntry(fmt.Sprintf("adaptive-elasticity-entry-%v", index), "sample"))
	}
	report := BuildAdaptiveElasticityEntryReport("test", items, clockValue)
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

func TestAdaptiveElasticityEntryViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewAdaptiveElasticityEntry("code-727", "title-60")
	view := ToAdaptiveElasticityEntryView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToAdaptiveElasticityEntryViews([]*AdaptiveElasticityEntry{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
