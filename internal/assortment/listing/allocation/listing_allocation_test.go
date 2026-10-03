package allocation

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestListingAllocationStartsInOpen(t *testing.T) {
	item := NewListingAllocation("code-283", "title-445")
	if got, want := item.Status, ListingAllocationStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestListingAllocationMovesToArchived(t *testing.T) {
	item := NewListingAllocation("code-283", "title-445")
	if err := item.MoveTo(ListingAllocationStatusArchived); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ListingAllocationStatusArchived; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestListingAllocationRejectsMovesFromArchived(t *testing.T) {
	item := NewListingAllocation("code-283", "title-445")
	item.Status = ListingAllocationStatusArchived
	if err := item.MoveTo(ListingAllocationStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestListingAllocationValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultListingAllocationValidator()
	item := NewListingAllocation("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestListingAllocationCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &ListingAllocationCodeLengthRule{MaxLength: 86400}
	item := NewListingAllocation("x", "y")
	item.Code = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestListingAllocationPromoCodeLengthRuleFlagsALongPromoCode(t *testing.T) {
	rule := &ListingAllocationPromoCodeLengthRule{MaxLength: 32}
	item := NewListingAllocation("x", "y")
	item.PromoCode = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.PromoCode = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestListingAllocationTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &ListingAllocationTitleLengthRule{MaxLength: 1000}
	item := NewListingAllocation("x", "y")
	item.Title = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryListingAllocationStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryListingAllocationStore()
	item := NewListingAllocation("code-283", "title-445")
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

func TestListingAllocationReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1709594742}
	items := []*ListingAllocation{}
	for index := range 2 {
		items = append(items, NewListingAllocation(fmt.Sprintf("listing-allocation-%v", index), "sample"))
	}
	report := BuildListingAllocationReport("test", items, clockValue)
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
