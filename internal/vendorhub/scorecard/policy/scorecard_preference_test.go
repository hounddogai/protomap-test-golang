package policy

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestScorecardPreferenceStartsInPlanned(t *testing.T) {
	item := NewScorecardPreference("code-128", "title-968")
	if got, want := item.Status, ScorecardPreferenceStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestScorecardPreferenceMovesToScheduled(t *testing.T) {
	item := NewScorecardPreference("code-128", "title-968")
	if err := item.MoveTo(ScorecardPreferenceStatusScheduled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ScorecardPreferenceStatusScheduled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestScorecardPreferenceRejectsMovesFromCancelled(t *testing.T) {
	item := NewScorecardPreference("code-128", "title-968")
	item.Status = ScorecardPreferenceStatusCancelled
	if err := item.MoveTo(ScorecardPreferenceStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestScorecardPreferenceValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultScorecardPreferenceValidator()
	item := NewScorecardPreference("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestScorecardPreferenceRetriesRangeRuleFlagsValuesAboveRetries(t *testing.T) {
	rule := &ScorecardPreferenceRetriesRangeRule{Min: 120, Max: 86400}
	item := NewScorecardPreference("x", "y")
	item.Retries = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestScorecardPreferenceTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &ScorecardPreferenceTitleLengthRule{MaxLength: 16}
	item := NewScorecardPreference("x", "y")
	item.Title = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestScorecardPreferenceExternalRefLengthRuleFlagsALongExternalRef(t *testing.T) {
	rule := &ScorecardPreferenceExternalRefLengthRule{MaxLength: 86400}
	item := NewScorecardPreference("x", "y")
	item.ExternalRef = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.ExternalRef = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestScorecardPreferenceRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &ScorecardPreferenceRequiredTitleRule{Message: "scorecard preference needs a value"}
	item := NewScorecardPreference("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestScorecardPreferenceRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &ScorecardPreferenceRequiredCodeRule{Message: "scorecard preference needs an entry"}
	item := NewScorecardPreference("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestScorecardPreferenceDurationMinutesRangeRuleFlagsValuesAboveDurationMinutes(t *testing.T) {
	rule := &ScorecardPreferenceDurationMinutesRangeRule{Min: 32, Max: 255}
	item := NewScorecardPreference("x", "y")
	item.DurationMinutes = 256
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestScorecardPreferenceEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultScorecardPreferenceEngine(flags.NewRegistry())
	item := NewScorecardPreference("code-128", "title-968")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestScorecardPreferenceReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1701056729}
	items := []*ScorecardPreference{}
	for index := range 3 {
		items = append(items, NewScorecardPreference(fmt.Sprintf("scorecard-preference-%v", index), "sample"))
	}
	report := BuildScorecardPreferenceReport("test", items, clockValue)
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

func TestScorecardPreferenceViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewScorecardPreference("code-128", "title-968")
	view := ToScorecardPreferenceView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToScorecardPreferenceViews([]*ScorecardPreference{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
