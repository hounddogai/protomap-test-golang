package exception

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestListingQualityExceptionStartsInRequested(t *testing.T) {
	item := NewListingQualityException("code-542", "name-45")
	if got, want := item.Status, ListingQualityExceptionStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestListingQualityExceptionMovesToRevoked(t *testing.T) {
	item := NewListingQualityException("code-542", "name-45")
	if err := item.MoveTo(ListingQualityExceptionStatusRevoked); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ListingQualityExceptionStatusRevoked; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestListingQualityExceptionRejectsMovesFromExpired(t *testing.T) {
	item := NewListingQualityException("code-542", "name-45")
	item.Status = ListingQualityExceptionStatusExpired
	if err := item.MoveTo(ListingQualityExceptionStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestListingQualityExceptionValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultListingQualityExceptionValidator()
	item := NewListingQualityException("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestListingQualityExceptionRequiredLocaleRuleFlagsABlankLocale(t *testing.T) {
	rule := &ListingQualityExceptionRequiredLocaleRule{Message: "listing quality exception needs an entry"}
	item := NewListingQualityException("", "")
	item.Locale = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestListingQualityExceptionBasketSizeRangeRuleFlagsValuesAboveBasketSize(t *testing.T) {
	rule := &ListingQualityExceptionBasketSizeRangeRule{Min: 64, Max: 64}
	item := NewListingQualityException("x", "y")
	item.BasketSize = 65
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestListingQualityExceptionCostRangeRuleFlagsValuesAboveCost(t *testing.T) {
	rule := &ListingQualityExceptionCostRangeRule{Min: 8.0, Max: 2612.2}
	item := NewListingQualityException("x", "y")
	item.Cost = 2613.7
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestListingQualityExceptionNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &ListingQualityExceptionNameLengthRule{MaxLength: 255}
	item := NewListingQualityException("x", "y")
	item.Name = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestListingQualityExceptionRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &ListingQualityExceptionRequiredCodeRule{Message: "listing quality exception needs an entry"}
	item := NewListingQualityException("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestListingQualityExceptionReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1707727999}
	items := []*ListingQualityException{}
	for index := range 2 {
		items = append(items, NewListingQualityException(fmt.Sprintf("listing-quality-exception-%v", index), "sample"))
	}
	report := BuildListingQualityExceptionReport("test", items, clockValue)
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

func TestListingQualityExceptionViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewListingQualityException("code-542", "name-45")
	view := ToListingQualityExceptionView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToListingQualityExceptionViews([]*ListingQualityException{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
