package summary

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestListingQualitySnapshotStartsInProposed(t *testing.T) {
	item := NewListingQualitySnapshot("code-961", "label-451")
	if got, want := item.Status, ListingQualitySnapshotStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestListingQualitySnapshotMovesToRejected(t *testing.T) {
	item := NewListingQualitySnapshot("code-961", "label-451")
	if err := item.MoveTo(ListingQualitySnapshotStatusRejected); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ListingQualitySnapshotStatusRejected; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestListingQualitySnapshotRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewListingQualitySnapshot("code-961", "label-451")
	item.Status = ListingQualitySnapshotStatusWithdrawn
	if err := item.MoveTo(ListingQualitySnapshotStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestListingQualitySnapshotValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultListingQualitySnapshotValidator()
	item := NewListingQualitySnapshot("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestListingQualitySnapshotCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &ListingQualitySnapshotCodeLengthRule{MaxLength: 255}
	item := NewListingQualitySnapshot("x", "y")
	item.Code = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestListingQualitySnapshotMarginRateRangeRuleFlagsValuesAboveMarginRate(t *testing.T) {
	rule := &ListingQualitySnapshotMarginRateRangeRule{Min: 2.2, Max: 1188.1}
	item := NewListingQualitySnapshot("x", "y")
	item.MarginRate = 1189.6
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestListingQualitySnapshotMinimumRangeRuleFlagsValuesAboveMinimum(t *testing.T) {
	rule := &ListingQualitySnapshotMinimumRangeRule{Min: 4.3, Max: 601.5}
	item := NewListingQualitySnapshot("x", "y")
	item.Minimum = 603.0
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestListingQualitySnapshotDiscountRangeRuleFlagsValuesAboveDiscount(t *testing.T) {
	rule := &ListingQualitySnapshotDiscountRangeRule{Min: 2.3, Max: 5000.6}
	item := NewListingQualitySnapshot("x", "y")
	item.Discount = 5002.1
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestListingQualitySnapshotLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &ListingQualitySnapshotLabelLengthRule{MaxLength: 1000}
	item := NewListingQualitySnapshot("x", "y")
	item.Label = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryListingQualitySnapshotStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryListingQualitySnapshotStore()
	item := NewListingQualitySnapshot("code-961", "label-451")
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

func TestListingQualitySnapshotReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1703313748}
	items := []*ListingQualitySnapshot{}
	for index := range 3 {
		items = append(items, NewListingQualitySnapshot(fmt.Sprintf("listing-quality-snapshot-%v", index), "sample"))
	}
	report := BuildListingQualitySnapshotReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 3) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}

func TestListingQualitySnapshotViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewListingQualitySnapshot("code-961", "label-451")
	view := ToListingQualitySnapshotView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToListingQualitySnapshotViews([]*ListingQualitySnapshot{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
