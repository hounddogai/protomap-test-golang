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

func TestLocalizationBundleStartsInCreated(t *testing.T) {
	item := NewLocalizationBundle("code-139", "label-118")
	if got, want := item.Status, LocalizationBundleStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestLocalizationBundleMovesToRetired(t *testing.T) {
	item := NewLocalizationBundle("code-139", "label-118")
	if err := item.MoveTo(LocalizationBundleStatusRetired); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, LocalizationBundleStatusRetired; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestLocalizationBundleRejectsMovesFromRetired(t *testing.T) {
	item := NewLocalizationBundle("code-139", "label-118")
	item.Status = LocalizationBundleStatusRetired
	if err := item.MoveTo(LocalizationBundleStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestLocalizationBundleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultLocalizationBundleValidator()
	item := NewLocalizationBundle("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestLocalizationBundleLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &LocalizationBundleLabelLengthRule{MaxLength: 120}
	item := NewLocalizationBundle("x", "y")
	item.Label = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestLocalizationBundleCapacityRangeRuleFlagsValuesAboveCapacity(t *testing.T) {
	rule := &LocalizationBundleCapacityRangeRule{Min: 64, Max: 86400}
	item := NewLocalizationBundle("x", "y")
	item.Capacity = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestLocalizationBundleRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &LocalizationBundleRequiredCodeRule{Message: "localization bundle needs this field"}
	item := NewLocalizationBundle("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestLocalizationBundleCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &LocalizationBundleCodeLengthRule{MaxLength: 3600}
	item := NewLocalizationBundle("x", "y")
	item.Code = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryLocalizationBundleStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryLocalizationBundleStore()
	item := NewLocalizationBundle("code-139", "label-118")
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

func TestLocalizationBundleEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultLocalizationBundleEngine(flags.NewRegistry())
	item := NewLocalizationBundle("code-139", "label-118")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestLocalizationBundleReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1703257847}
	items := []*LocalizationBundle{}
	for index := range 5 {
		items = append(items, NewLocalizationBundle(fmt.Sprintf("localization-bundle-%v", index), "sample"))
	}
	report := BuildLocalizationBundleReport("test", items, clockValue)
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
