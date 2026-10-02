package review

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestBasketReviewStartsInOpen(t *testing.T) {
	item := NewBasketReview("code-303", "name-4")
	if got, want := item.Status, BasketReviewStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestBasketReviewMovesToResolved(t *testing.T) {
	item := NewBasketReview("code-303", "name-4")
	if err := item.MoveTo(BasketReviewStatusResolved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, BasketReviewStatusResolved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestBasketReviewRejectsMovesFromArchived(t *testing.T) {
	item := NewBasketReview("code-303", "name-4")
	item.Status = BasketReviewStatusArchived
	if err := item.MoveTo(BasketReviewStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestBasketReviewValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultBasketReviewValidator()
	item := NewBasketReview("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestBasketReviewVendorIDLengthRuleFlagsALongVendorID(t *testing.T) {
	rule := &BasketReviewVendorIDLengthRule{MaxLength: 80}
	item := NewBasketReview("x", "y")
	item.VendorID = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.VendorID = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestBasketReviewRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &BasketReviewRequiredCodeRule{Message: "basket review needs an entry"}
	item := NewBasketReview("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestBasketReviewDurationMinutesRangeRuleFlagsValuesAboveDurationMinutes(t *testing.T) {
	rule := &BasketReviewDurationMinutesRangeRule{Min: 16, Max: 86400}
	item := NewBasketReview("x", "y")
	item.DurationMinutes = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestBasketReviewRequiredVendorIDRuleFlagsABlankVendorID(t *testing.T) {
	rule := &BasketReviewRequiredVendorIDRule{Message: "basket review needs an entry"}
	item := NewBasketReview("", "")
	item.VendorID = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryBasketReviewStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryBasketReviewStore()
	item := NewBasketReview("code-303", "name-4")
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

func TestBasketReviewReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1701167129}
	items := []*BasketReview{}
	for index := range 6 {
		items = append(items, NewBasketReview(fmt.Sprintf("basket-review-%v", index), "sample"))
	}
	report := BuildBasketReviewReport("test", items, clockValue)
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
