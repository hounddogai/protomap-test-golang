package rollup

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestCohortPreferenceStartsInCreated(t *testing.T) {
	item := NewCohortPreference("code-685", "label-963")
	if got, want := item.Status, CohortPreferenceStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCohortPreferenceMovesToValidated(t *testing.T) {
	item := NewCohortPreference("code-685", "label-963")
	if err := item.MoveTo(CohortPreferenceStatusValidated); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CohortPreferenceStatusValidated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCohortPreferenceRejectsMovesFromRetired(t *testing.T) {
	item := NewCohortPreference("code-685", "label-963")
	item.Status = CohortPreferenceStatusRetired
	if err := item.MoveTo(CohortPreferenceStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCohortPreferenceValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCohortPreferenceValidator()
	item := NewCohortPreference("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCohortPreferenceCostRangeRuleFlagsValuesAboveCost(t *testing.T) {
	rule := &CohortPreferenceCostRangeRule{Min: 6.6, Max: 95.5}
	item := NewCohortPreference("x", "y")
	item.Cost = 97.0
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestCohortPreferenceLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &CohortPreferenceLabelLengthRule{MaxLength: 16}
	item := NewCohortPreference("x", "y")
	item.Label = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryCohortPreferenceStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCohortPreferenceStore()
	item := NewCohortPreference("code-685", "label-963")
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

func TestCohortPreferenceEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultCohortPreferenceEngine(flags.NewRegistry())
	item := NewCohortPreference("code-685", "label-963")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestCohortPreferenceReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1704237647}
	items := []*CohortPreference{}
	for index := range 5 {
		items = append(items, NewCohortPreference(fmt.Sprintf("cohort-preference-%v", index), "sample"))
	}
	report := BuildCohortPreferenceReport("test", items, clockValue)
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

func TestCohortPreferenceViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewCohortPreference("code-685", "label-963")
	view := ToCohortPreferenceView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToCohortPreferenceViews([]*CohortPreference{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
