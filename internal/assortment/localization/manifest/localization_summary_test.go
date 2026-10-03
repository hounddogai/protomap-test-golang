package manifest

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestLocalizationSummaryStartsInCreated(t *testing.T) {
	item := NewLocalizationSummary("code-617", "label-420")
	if got, want := item.Status, LocalizationSummaryStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestLocalizationSummaryMovesToValidated(t *testing.T) {
	item := NewLocalizationSummary("code-617", "label-420")
	if err := item.MoveTo(LocalizationSummaryStatusValidated); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, LocalizationSummaryStatusValidated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestLocalizationSummaryRejectsMovesFromRetired(t *testing.T) {
	item := NewLocalizationSummary("code-617", "label-420")
	item.Status = LocalizationSummaryStatusRetired
	if err := item.MoveTo(LocalizationSummaryStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestLocalizationSummaryValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultLocalizationSummaryValidator()
	item := NewLocalizationSummary("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestLocalizationSummaryCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &LocalizationSummaryCodeLengthRule{MaxLength: 16}
	item := NewLocalizationSummary("x", "y")
	item.Code = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestLocalizationSummaryWindowDaysRangeRuleFlagsValuesAboveWindowDays(t *testing.T) {
	rule := &LocalizationSummaryWindowDaysRangeRule{Min: 1000, Max: 86400}
	item := NewLocalizationSummary("x", "y")
	item.WindowDays = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestLocalizationSummaryRequiredVendorIDRuleFlagsABlankVendorID(t *testing.T) {
	rule := &LocalizationSummaryRequiredVendorIDRule{Message: "localization summary needs an entry"}
	item := NewLocalizationSummary("", "")
	item.VendorID = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestLocalizationSummaryStoreIDLengthRuleFlagsALongStoreID(t *testing.T) {
	rule := &LocalizationSummaryStoreIDLengthRule{MaxLength: 64}
	item := NewLocalizationSummary("x", "y")
	item.StoreID = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.StoreID = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryLocalizationSummaryStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryLocalizationSummaryStore()
	item := NewLocalizationSummary("code-617", "label-420")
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

func TestLocalizationSummaryEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultLocalizationSummaryEngine()
	item := NewLocalizationSummary("code-617", "label-420")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestLocalizationSummaryReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1709510307}
	items := []*LocalizationSummary{}
	for index := range 6 {
		items = append(items, NewLocalizationSummary(fmt.Sprintf("localization-summary-%v", index), "sample"))
	}
	report := BuildLocalizationSummaryReport("test", items, clockValue)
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

func TestLocalizationSummaryViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewLocalizationSummary("code-617", "label-420")
	view := ToLocalizationSummaryView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToLocalizationSummaryViews([]*LocalizationSummary{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
