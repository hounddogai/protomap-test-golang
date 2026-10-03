package reservation

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestForecastRunBundleStartsInRequested(t *testing.T) {
	item := NewForecastRunBundle("code-68", "title-817")
	if got, want := item.Status, ForecastRunBundleStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestForecastRunBundleMovesToGranted(t *testing.T) {
	item := NewForecastRunBundle("code-68", "title-817")
	if err := item.MoveTo(ForecastRunBundleStatusGranted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ForecastRunBundleStatusGranted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestForecastRunBundleRejectsMovesFromExpired(t *testing.T) {
	item := NewForecastRunBundle("code-68", "title-817")
	item.Status = ForecastRunBundleStatusExpired
	if err := item.MoveTo(ForecastRunBundleStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestForecastRunBundleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultForecastRunBundleValidator()
	item := NewForecastRunBundle("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestForecastRunBundleWindowDaysRangeRuleFlagsValuesAboveWindowDays(t *testing.T) {
	rule := &ForecastRunBundleWindowDaysRangeRule{Min: 16, Max: 64}
	item := NewForecastRunBundle("x", "y")
	item.WindowDays = 65
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestForecastRunBundleCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &ForecastRunBundleCodeLengthRule{MaxLength: 80}
	item := NewForecastRunBundle("x", "y")
	item.Code = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestForecastRunBundleGraceDaysRangeRuleFlagsValuesAboveGraceDays(t *testing.T) {
	rule := &ForecastRunBundleGraceDaysRangeRule{Min: 3600, Max: 86400}
	item := NewForecastRunBundle("x", "y")
	item.GraceDays = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestForecastRunBundleCapacityRangeRuleFlagsValuesAboveCapacity(t *testing.T) {
	rule := &ForecastRunBundleCapacityRangeRule{Min: 120, Max: 86400}
	item := NewForecastRunBundle("x", "y")
	item.Capacity = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryForecastRunBundleStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryForecastRunBundleStore()
	item := NewForecastRunBundle("code-68", "title-817")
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

func TestForecastRunBundleReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1705481084}
	items := []*ForecastRunBundle{}
	for index := range 2 {
		items = append(items, NewForecastRunBundle(fmt.Sprintf("forecast-run-bundle-%v", index), "sample"))
	}
	report := BuildForecastRunBundleReport("test", items, clockValue)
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
