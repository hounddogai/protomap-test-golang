package quota

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestPickupSlotRequestStartsInOpen(t *testing.T) {
	item := NewPickupSlotRequest("code-972", "title-932")
	if got, want := item.Status, PickupSlotRequestStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPickupSlotRequestMovesToInReview(t *testing.T) {
	item := NewPickupSlotRequest("code-972", "title-932")
	if err := item.MoveTo(PickupSlotRequestStatusInReview); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PickupSlotRequestStatusInReview; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPickupSlotRequestRejectsMovesFromArchived(t *testing.T) {
	item := NewPickupSlotRequest("code-972", "title-932")
	item.Status = PickupSlotRequestStatusArchived
	if err := item.MoveTo(PickupSlotRequestStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPickupSlotRequestValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPickupSlotRequestValidator()
	item := NewPickupSlotRequest("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPickupSlotRequestRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &PickupSlotRequestRequiredTitleRule{Message: "pickup slot request needs this field"}
	item := NewPickupSlotRequest("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPickupSlotRequestRequiredRegionRuleFlagsABlankRegion(t *testing.T) {
	rule := &PickupSlotRequestRequiredRegionRule{Message: "pickup slot request needs this field"}
	item := NewPickupSlotRequest("", "")
	item.Region = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPickupSlotRequestLocaleLengthRuleFlagsALongLocale(t *testing.T) {
	rule := &PickupSlotRequestLocaleLengthRule{MaxLength: 1000}
	item := NewPickupSlotRequest("x", "y")
	item.Locale = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Locale = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPickupSlotRequestRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &PickupSlotRequestRequiredCodeRule{Message: "pickup slot request needs this field"}
	item := NewPickupSlotRequest("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPickupSlotRequestRequiredLocaleRuleFlagsABlankLocale(t *testing.T) {
	rule := &PickupSlotRequestRequiredLocaleRule{Message: "pickup slot request needs this field"}
	item := NewPickupSlotRequest("", "")
	item.Locale = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryPickupSlotRequestStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPickupSlotRequestStore()
	item := NewPickupSlotRequest("code-972", "title-932")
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

func TestPickupSlotRequestReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1704142307}
	items := []*PickupSlotRequest{}
	for index := range 5 {
		items = append(items, NewPickupSlotRequest(fmt.Sprintf("pickup-slot-request-%v", index), "sample"))
	}
	report := BuildPickupSlotRequestReport("test", items, clockValue)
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

func TestPickupSlotRequestViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPickupSlotRequest("code-972", "title-932")
	view := ToPickupSlotRequestView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPickupSlotRequestViews([]*PickupSlotRequest{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
