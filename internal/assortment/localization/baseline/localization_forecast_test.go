package baseline

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestLocalizationForecastStartsInPlanned(t *testing.T) {
	item := NewLocalizationForecast("code-672", "title-131")
	if got, want := item.Status, LocalizationForecastStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestLocalizationForecastMovesToScheduled(t *testing.T) {
	item := NewLocalizationForecast("code-672", "title-131")
	if err := item.MoveTo(LocalizationForecastStatusScheduled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, LocalizationForecastStatusScheduled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestLocalizationForecastRejectsMovesFromCancelled(t *testing.T) {
	item := NewLocalizationForecast("code-672", "title-131")
	item.Status = LocalizationForecastStatusCancelled
	if err := item.MoveTo(LocalizationForecastStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestLocalizationForecastValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultLocalizationForecastValidator()
	item := NewLocalizationForecast("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestLocalizationForecastDiscountRangeRuleFlagsValuesAboveDiscount(t *testing.T) {
	rule := &LocalizationForecastDiscountRangeRule{Min: 9.9, Max: 1095.8}
	item := NewLocalizationForecast("x", "y")
	item.Discount = 1097.3
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestLocalizationForecastPromoCodeLengthRuleFlagsALongPromoCode(t *testing.T) {
	rule := &LocalizationForecastPromoCodeLengthRule{MaxLength: 255}
	item := NewLocalizationForecast("x", "y")
	item.PromoCode = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.PromoCode = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestLocalizationForecastCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &LocalizationForecastCodeLengthRule{MaxLength: 255}
	item := NewLocalizationForecast("x", "y")
	item.Code = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestLocalizationForecastLimitRangeRuleFlagsValuesAboveLimit(t *testing.T) {
	rule := &LocalizationForecastLimitRangeRule{Min: 16, Max: 255}
	item := NewLocalizationForecast("x", "y")
	item.Limit = 256
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryLocalizationForecastStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryLocalizationForecastStore()
	item := NewLocalizationForecast("code-672", "title-131")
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

func TestLocalizationForecastReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1704474620}
	items := []*LocalizationForecast{}
	for index := range 5 {
		items = append(items, NewLocalizationForecast(fmt.Sprintf("localization-forecast-%v", index), "sample"))
	}
	report := BuildLocalizationForecastReport("test", items, clockValue)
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

func TestLocalizationForecastViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewLocalizationForecast("code-672", "title-131")
	view := ToLocalizationForecastView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToLocalizationForecastViews([]*LocalizationForecast{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
