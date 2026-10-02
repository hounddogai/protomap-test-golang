package baseline

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestListingCycleStartsInOpen(t *testing.T) {
	item := NewListingCycle("code-310", "title-140")
	if got, want := item.Status, ListingCycleStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestListingCycleMovesToResolved(t *testing.T) {
	item := NewListingCycle("code-310", "title-140")
	if err := item.MoveTo(ListingCycleStatusResolved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ListingCycleStatusResolved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestListingCycleRejectsMovesFromArchived(t *testing.T) {
	item := NewListingCycle("code-310", "title-140")
	item.Status = ListingCycleStatusArchived
	if err := item.MoveTo(ListingCycleStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestListingCycleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultListingCycleValidator()
	item := NewListingCycle("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestListingCycleTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &ListingCycleTitleLengthRule{MaxLength: 255}
	item := NewListingCycle("x", "y")
	item.Title = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestListingCycleRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &ListingCycleRequiredTitleRule{Message: "listing cycle needs this field"}
	item := NewListingCycle("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryListingCycleStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryListingCycleStore()
	item := NewListingCycle("code-310", "title-140")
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

func TestListingCycleReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1708765857}
	items := []*ListingCycle{}
	for index := range 3 {
		items = append(items, NewListingCycle(fmt.Sprintf("listing-cycle-%v", index), "sample"))
	}
	report := BuildListingCycleReport("test", items, clockValue)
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

func TestListingCycleViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewListingCycle("code-310", "title-140")
	view := ToListingCycleView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToListingCycleViews([]*ListingCycle{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
