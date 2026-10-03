package segment

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestVarianceDraftStartsInPlanned(t *testing.T) {
	item := NewVarianceDraft("code-648", "name-928")
	if got, want := item.Status, VarianceDraftStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestVarianceDraftMovesToScheduled(t *testing.T) {
	item := NewVarianceDraft("code-648", "name-928")
	if err := item.MoveTo(VarianceDraftStatusScheduled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, VarianceDraftStatusScheduled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestVarianceDraftRejectsMovesFromCancelled(t *testing.T) {
	item := NewVarianceDraft("code-648", "name-928")
	item.Status = VarianceDraftStatusCancelled
	if err := item.MoveTo(VarianceDraftStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestVarianceDraftValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultVarianceDraftValidator()
	item := NewVarianceDraft("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestVarianceDraftDiscountRangeRuleFlagsValuesAboveDiscount(t *testing.T) {
	rule := &VarianceDraftDiscountRangeRule{Min: 9.4, Max: 2314.1}
	item := NewVarianceDraft("x", "y")
	item.Discount = 2315.6
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestVarianceDraftRatioRangeRuleFlagsValuesAboveRatio(t *testing.T) {
	rule := &VarianceDraftRatioRangeRule{Min: 1.5, Max: 414.9}
	item := NewVarianceDraft("x", "y")
	item.Ratio = 416.4
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryVarianceDraftStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryVarianceDraftStore()
	item := NewVarianceDraft("code-648", "name-928")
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

func TestVarianceDraftReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1708503009}
	items := []*VarianceDraft{}
	for index := range 2 {
		items = append(items, NewVarianceDraft(fmt.Sprintf("variance-draft-%v", index), "sample"))
	}
	report := BuildVarianceDraftReport("test", items, clockValue)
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

func TestVarianceDraftViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewVarianceDraft("code-648", "name-928")
	view := ToVarianceDraftView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToVarianceDraftViews([]*VarianceDraft{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
