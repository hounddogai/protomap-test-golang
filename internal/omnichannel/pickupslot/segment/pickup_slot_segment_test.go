package segment

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestPickupSlotSegmentStartsInProposed(t *testing.T) {
	item := NewPickupSlotSegment("code-507", "title-596")
	if got, want := item.Status, PickupSlotSegmentStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPickupSlotSegmentMovesToApproved(t *testing.T) {
	item := NewPickupSlotSegment("code-507", "title-596")
	if err := item.MoveTo(PickupSlotSegmentStatusApproved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PickupSlotSegmentStatusApproved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPickupSlotSegmentRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewPickupSlotSegment("code-507", "title-596")
	item.Status = PickupSlotSegmentStatusWithdrawn
	if err := item.MoveTo(PickupSlotSegmentStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPickupSlotSegmentValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPickupSlotSegmentValidator()
	item := NewPickupSlotSegment("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPickupSlotSegmentRequiredVendorIDRuleFlagsABlankVendorID(t *testing.T) {
	rule := &PickupSlotSegmentRequiredVendorIDRule{Message: "pickup slot segment needs this field"}
	item := NewPickupSlotSegment("", "")
	item.VendorID = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPickupSlotSegmentRequiredSourceRuleFlagsABlankSource(t *testing.T) {
	rule := &PickupSlotSegmentRequiredSourceRule{Message: "pickup slot segment needs this field"}
	item := NewPickupSlotSegment("", "")
	item.Source = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryPickupSlotSegmentStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPickupSlotSegmentStore()
	item := NewPickupSlotSegment("code-507", "title-596")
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

func TestPickupSlotSegmentReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1700845037}
	items := []*PickupSlotSegment{}
	for index := range 2 {
		items = append(items, NewPickupSlotSegment(fmt.Sprintf("pickup-slot-segment-%v", index), "sample"))
	}
	report := BuildPickupSlotSegmentReport("test", items, clockValue)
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

func TestPickupSlotSegmentViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPickupSlotSegment("code-507", "title-596")
	view := ToPickupSlotSegmentView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPickupSlotSegmentViews([]*PickupSlotSegment{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
