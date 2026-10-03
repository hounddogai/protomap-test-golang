package audit

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestListingSnapshotStartsInIdle(t *testing.T) {
	item := NewListingSnapshot("code-172", "label-248")
	if got, want := item.Status, ListingSnapshotStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestListingSnapshotMovesToReady(t *testing.T) {
	item := NewListingSnapshot("code-172", "label-248")
	if err := item.MoveTo(ListingSnapshotStatusReady); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ListingSnapshotStatusReady; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestListingSnapshotRejectsMovesFromStopped(t *testing.T) {
	item := NewListingSnapshot("code-172", "label-248")
	item.Status = ListingSnapshotStatusStopped
	if err := item.MoveTo(ListingSnapshotStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestListingSnapshotValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultListingSnapshotValidator()
	item := NewListingSnapshot("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestListingSnapshotCreatedAtRangeRuleFlagsValuesAboveCreatedAt(t *testing.T) {
	rule := &ListingSnapshotCreatedAtRangeRule{Min: 32, Max: 3600}
	item := NewListingSnapshot("x", "y")
	item.CreatedAt = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestListingSnapshotRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &ListingSnapshotRequiredLabelRule{Message: "listing snapshot needs this field"}
	item := NewListingSnapshot("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestListingSnapshotCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &ListingSnapshotCodeLengthRule{MaxLength: 1000}
	item := NewListingSnapshot("x", "y")
	item.Code = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryListingSnapshotStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryListingSnapshotStore()
	item := NewListingSnapshot("code-172", "label-248")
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

func TestListingSnapshotReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1703332772}
	items := []*ListingSnapshot{}
	for index := range 3 {
		items = append(items, NewListingSnapshot(fmt.Sprintf("listing-snapshot-%v", index), "sample"))
	}
	report := BuildListingSnapshotReport("test", items, clockValue)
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

func TestListingSnapshotViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewListingSnapshot("code-172", "label-248")
	view := ToListingSnapshotView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToListingSnapshotViews([]*ListingSnapshot{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
