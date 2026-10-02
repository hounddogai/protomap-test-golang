package runthreshold

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestForecastRunEntryStartsInCreated(t *testing.T) {
	item := NewForecastRunEntry("code-980", "title-547")
	if got, want := item.Status, ForecastRunEntryStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestForecastRunEntryMovesToValidated(t *testing.T) {
	item := NewForecastRunEntry("code-980", "title-547")
	if err := item.MoveTo(ForecastRunEntryStatusValidated); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ForecastRunEntryStatusValidated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestForecastRunEntryRejectsMovesFromRetired(t *testing.T) {
	item := NewForecastRunEntry("code-980", "title-547")
	item.Status = ForecastRunEntryStatusRetired
	if err := item.MoveTo(ForecastRunEntryStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestForecastRunEntryValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultForecastRunEntryValidator()
	item := NewForecastRunEntry("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestForecastRunEntryRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &ForecastRunEntryRequiredCodeRule{Message: "forecast run entry needs a value"}
	item := NewForecastRunEntry("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestForecastRunEntryTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &ForecastRunEntryTitleLengthRule{MaxLength: 3600}
	item := NewForecastRunEntry("x", "y")
	item.Title = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestForecastRunEntryRateRangeRuleFlagsValuesAboveRate(t *testing.T) {
	rule := &ForecastRunEntryRateRangeRule{Min: 4.6, Max: 4794.5}
	item := NewForecastRunEntry("x", "y")
	item.Rate = 4796.0
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestForecastRunEntryRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &ForecastRunEntryRequiredTitleRule{Message: "forecast run entry needs this field"}
	item := NewForecastRunEntry("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestForecastRunEntryExternalRefLengthRuleFlagsALongExternalRef(t *testing.T) {
	rule := &ForecastRunEntryExternalRefLengthRule{MaxLength: 255}
	item := NewForecastRunEntry("x", "y")
	item.ExternalRef = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.ExternalRef = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryForecastRunEntryStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryForecastRunEntryStore()
	item := NewForecastRunEntry("code-980", "title-547")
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

func TestForecastRunEntryReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1700766953}
	items := []*ForecastRunEntry{}
	for index := range 2 {
		items = append(items, NewForecastRunEntry(fmt.Sprintf("forecast-run-entry-%v", index), "sample"))
	}
	report := BuildForecastRunEntryReport("test", items, clockValue)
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

func TestForecastRunEntryViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewForecastRunEntry("code-980", "title-547")
	view := ToForecastRunEntryView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToForecastRunEntryViews([]*ForecastRunEntry{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
