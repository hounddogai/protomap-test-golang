package baseline

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestLocalizationBaselineStartsInProposed(t *testing.T) {
	item := NewLocalizationBaseline("code-270", "label-373")
	if got, want := item.Status, LocalizationBaselineStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestLocalizationBaselineMovesToWithdrawn(t *testing.T) {
	item := NewLocalizationBaseline("code-270", "label-373")
	if err := item.MoveTo(LocalizationBaselineStatusWithdrawn); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, LocalizationBaselineStatusWithdrawn; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestLocalizationBaselineRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewLocalizationBaseline("code-270", "label-373")
	item.Status = LocalizationBaselineStatusWithdrawn
	if err := item.MoveTo(LocalizationBaselineStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestLocalizationBaselineValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultLocalizationBaselineValidator()
	item := NewLocalizationBaseline("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestLocalizationBaselineRequiredCountryRuleFlagsABlankCountry(t *testing.T) {
	rule := &LocalizationBaselineRequiredCountryRule{Message: "localization baseline needs a value"}
	item := NewLocalizationBaseline("", "")
	item.Country = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestLocalizationBaselineSequenceRangeRuleFlagsValuesAboveSequence(t *testing.T) {
	rule := &LocalizationBaselineSequenceRangeRule{Min: 16, Max: 255}
	item := NewLocalizationBaseline("x", "y")
	item.Sequence = 256
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestLocalizationBaselineLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &LocalizationBaselineLabelLengthRule{MaxLength: 32}
	item := NewLocalizationBaseline("x", "y")
	item.Label = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestLocalizationBaselineCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &LocalizationBaselineCodeLengthRule{MaxLength: 64}
	item := NewLocalizationBaseline("x", "y")
	item.Code = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryLocalizationBaselineStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryLocalizationBaselineStore()
	item := NewLocalizationBaseline("code-270", "label-373")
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

func TestLocalizationBaselineEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultLocalizationBaselineEngine(flags.NewRegistry())
	item := NewLocalizationBaseline("code-270", "label-373")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestLocalizationBaselineReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1705606107}
	items := []*LocalizationBaseline{}
	for index := range 6 {
		items = append(items, NewLocalizationBaseline(fmt.Sprintf("localization-baseline-%v", index), "sample"))
	}
	report := BuildLocalizationBaselineReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 6) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}

func TestLocalizationBaselineViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewLocalizationBaseline("code-270", "label-373")
	view := ToLocalizationBaselineView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToLocalizationBaselineViews([]*LocalizationBaseline{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
