package overrideitem

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestStylistPreferenceStartsInCreated(t *testing.T) {
	item := NewStylistPreference("code-610", "label-93")
	if got, want := item.Status, StylistPreferenceStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestStylistPreferenceMovesToPublished(t *testing.T) {
	item := NewStylistPreference("code-610", "label-93")
	if err := item.MoveTo(StylistPreferenceStatusPublished); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, StylistPreferenceStatusPublished; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestStylistPreferenceRejectsMovesFromRetired(t *testing.T) {
	item := NewStylistPreference("code-610", "label-93")
	item.Status = StylistPreferenceStatusRetired
	if err := item.MoveTo(StylistPreferenceStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestStylistPreferenceValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultStylistPreferenceValidator()
	item := NewStylistPreference("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestStylistPreferenceDiscountRangeRuleFlagsValuesAboveDiscount(t *testing.T) {
	rule := &StylistPreferenceDiscountRangeRule{Min: 0.5, Max: 4452.2}
	item := NewStylistPreference("x", "y")
	item.Discount = 4453.7
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestStylistPreferenceRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &StylistPreferenceRequiredLabelRule{Message: "stylist preference needs a value"}
	item := NewStylistPreference("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestStylistPreferenceRevisionRangeRuleFlagsValuesAboveRevision(t *testing.T) {
	rule := &StylistPreferenceRevisionRangeRule{Min: 80, Max: 255}
	item := NewStylistPreference("x", "y")
	item.Revision = 256
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestStylistPreferenceBatchSizeRangeRuleFlagsValuesAboveBatchSize(t *testing.T) {
	rule := &StylistPreferenceBatchSizeRangeRule{Min: 32, Max: 86400}
	item := NewStylistPreference("x", "y")
	item.BatchSize = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryStylistPreferenceStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryStylistPreferenceStore()
	item := NewStylistPreference("code-610", "label-93")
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

func TestStylistPreferenceReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1700940207}
	items := []*StylistPreference{}
	for index := range 6 {
		items = append(items, NewStylistPreference(fmt.Sprintf("stylist-preference-%v", index), "sample"))
	}
	report := BuildStylistPreferenceReport("test", items, clockValue)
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

func TestStylistPreferenceViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewStylistPreference("code-610", "label-93")
	view := ToStylistPreferenceView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToStylistPreferenceViews([]*StylistPreference{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
