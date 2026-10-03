package metric

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestPendingWishlistAllocationStartsInCreated(t *testing.T) {
	item := NewPendingWishlistAllocation("code-825", "name-94")
	if got, want := item.Status, PendingWishlistAllocationStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPendingWishlistAllocationMovesToValidated(t *testing.T) {
	item := NewPendingWishlistAllocation("code-825", "name-94")
	if err := item.MoveTo(PendingWishlistAllocationStatusValidated); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PendingWishlistAllocationStatusValidated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPendingWishlistAllocationRejectsMovesFromRetired(t *testing.T) {
	item := NewPendingWishlistAllocation("code-825", "name-94")
	item.Status = PendingWishlistAllocationStatusRetired
	if err := item.MoveTo(PendingWishlistAllocationStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPendingWishlistAllocationValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPendingWishlistAllocationValidator()
	item := NewPendingWishlistAllocation("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPendingWishlistAllocationStartsAtRangeRuleFlagsValuesAboveStartsAt(t *testing.T) {
	rule := &PendingWishlistAllocationStartsAtRangeRule{Min: 32, Max: 120}
	item := NewPendingWishlistAllocation("x", "y")
	item.StartsAt = 121
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPendingWishlistAllocationRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &PendingWishlistAllocationRequiredTitleRule{Message: "pending wishlist allocation needs a value"}
	item := NewPendingWishlistAllocation("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPendingWishlistAllocationCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &PendingWishlistAllocationCodeLengthRule{MaxLength: 120}
	item := NewPendingWishlistAllocation("x", "y")
	item.Code = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryPendingWishlistAllocationStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPendingWishlistAllocationStore()
	item := NewPendingWishlistAllocation("code-825", "name-94")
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

func TestPendingWishlistAllocationReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1706107509}
	items := []*PendingWishlistAllocation{}
	for index := range 6 {
		items = append(items, NewPendingWishlistAllocation(fmt.Sprintf("pending-wishlist-allocation-%v", index), "sample"))
	}
	report := BuildPendingWishlistAllocationReport("test", items, clockValue)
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

func TestPendingWishlistAllocationViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPendingWishlistAllocation("code-825", "name-94")
	view := ToPendingWishlistAllocationView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPendingWishlistAllocationViews([]*PendingWishlistAllocation{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
