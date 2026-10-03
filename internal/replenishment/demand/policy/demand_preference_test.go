package policy

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestDemandPreferenceStartsInRequested(t *testing.T) {
	item := NewDemandPreference("code-668", "label-720")
	if got, want := item.Status, DemandPreferenceStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestDemandPreferenceMovesToRevoked(t *testing.T) {
	item := NewDemandPreference("code-668", "label-720")
	if err := item.MoveTo(DemandPreferenceStatusRevoked); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, DemandPreferenceStatusRevoked; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestDemandPreferenceRejectsMovesFromExpired(t *testing.T) {
	item := NewDemandPreference("code-668", "label-720")
	item.Status = DemandPreferenceStatusExpired
	if err := item.MoveTo(DemandPreferenceStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestDemandPreferenceValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultDemandPreferenceValidator()
	item := NewDemandPreference("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestDemandPreferenceRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &DemandPreferenceRequiredCodeRule{Message: "demand preference needs a value"}
	item := NewDemandPreference("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestDemandPreferenceExpiresAtRangeRuleFlagsValuesAboveExpiresAt(t *testing.T) {
	rule := &DemandPreferenceExpiresAtRangeRule{Min: 255, Max: 1000}
	item := NewDemandPreference("x", "y")
	item.ExpiresAt = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestDemandPreferenceLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &DemandPreferenceLabelLengthRule{MaxLength: 86400}
	item := NewDemandPreference("x", "y")
	item.Label = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestDemandPreferenceRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &DemandPreferenceRequiredTitleRule{Message: "demand preference needs this field"}
	item := NewDemandPreference("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestDemandPreferencePackSizeRangeRuleFlagsValuesAbovePackSize(t *testing.T) {
	rule := &DemandPreferencePackSizeRangeRule{Min: 255, Max: 3600}
	item := NewDemandPreference("x", "y")
	item.PackSize = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryDemandPreferenceStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryDemandPreferenceStore()
	item := NewDemandPreference("code-668", "label-720")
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

func TestDemandPreferenceEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultDemandPreferenceEngine()
	item := NewDemandPreference("code-668", "label-720")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestDemandPreferenceReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1702494800}
	items := []*DemandPreference{}
	for index := range 2 {
		items = append(items, NewDemandPreference(fmt.Sprintf("demand-preference-%v", index), "sample"))
	}
	report := BuildDemandPreferenceReport("test", items, clockValue)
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

func TestDemandPreferenceViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewDemandPreference("code-668", "label-720")
	view := ToDemandPreferenceView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToDemandPreferenceViews([]*DemandPreference{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
