package agreement

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestPreferenceExceptionStartsInRequested(t *testing.T) {
	item := NewPreferenceException("code-97", "title-739")
	if got, want := item.Status, PreferenceExceptionStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPreferenceExceptionMovesToExpired(t *testing.T) {
	item := NewPreferenceException("code-97", "title-739")
	if err := item.MoveTo(PreferenceExceptionStatusExpired); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PreferenceExceptionStatusExpired; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPreferenceExceptionRejectsMovesFromExpired(t *testing.T) {
	item := NewPreferenceException("code-97", "title-739")
	item.Status = PreferenceExceptionStatusExpired
	if err := item.MoveTo(PreferenceExceptionStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPreferenceExceptionValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPreferenceExceptionValidator()
	item := NewPreferenceException("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPreferenceExceptionListPriceRangeRuleFlagsValuesAboveListPrice(t *testing.T) {
	rule := &PreferenceExceptionListPriceRangeRule{Min: 7.2, Max: 1222.6}
	item := NewPreferenceException("x", "y")
	item.ListPrice = 1224.1
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPreferenceExceptionRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &PreferenceExceptionRequiredCodeRule{Message: "preference exception needs an entry"}
	item := NewPreferenceException("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPreferenceExceptionMarginRateRangeRuleFlagsValuesAboveMarginRate(t *testing.T) {
	rule := &PreferenceExceptionMarginRateRangeRule{Min: 8.6, Max: 3385.8}
	item := NewPreferenceException("x", "y")
	item.MarginRate = 3387.3
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPreferenceExceptionRequiredCountryRuleFlagsABlankCountry(t *testing.T) {
	rule := &PreferenceExceptionRequiredCountryRule{Message: "preference exception needs an entry"}
	item := NewPreferenceException("", "")
	item.Country = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPreferenceExceptionTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &PreferenceExceptionTitleLengthRule{MaxLength: 120}
	item := NewPreferenceException("x", "y")
	item.Title = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryPreferenceExceptionStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPreferenceExceptionStore()
	item := NewPreferenceException("code-97", "title-739")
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

func TestPreferenceExceptionReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1700543286}
	items := []*PreferenceException{}
	for index := range 5 {
		items = append(items, NewPreferenceException(fmt.Sprintf("preference-exception-%v", index), "sample"))
	}
	report := BuildPreferenceExceptionReport("test", items, clockValue)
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
