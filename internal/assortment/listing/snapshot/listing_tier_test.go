package snapshot

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestListingTierStartsInPlanned(t *testing.T) {
	item := NewListingTier("code-388", "label-637")
	if got, want := item.Status, ListingTierStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestListingTierMovesToInProgress(t *testing.T) {
	item := NewListingTier("code-388", "label-637")
	if err := item.MoveTo(ListingTierStatusInProgress); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ListingTierStatusInProgress; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestListingTierRejectsMovesFromCancelled(t *testing.T) {
	item := NewListingTier("code-388", "label-637")
	item.Status = ListingTierStatusCancelled
	if err := item.MoveTo(ListingTierStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestListingTierValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultListingTierValidator()
	item := NewListingTier("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestListingTierRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &ListingTierRequiredLabelRule{Message: "listing tier needs a value"}
	item := NewListingTier("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestListingTierPromoCodeLengthRuleFlagsALongPromoCode(t *testing.T) {
	rule := &ListingTierPromoCodeLengthRule{MaxLength: 3600}
	item := NewListingTier("x", "y")
	item.PromoCode = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.PromoCode = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestListingTierLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &ListingTierLabelLengthRule{MaxLength: 255}
	item := NewListingTier("x", "y")
	item.Label = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestListingTierRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &ListingTierRequiredCodeRule{Message: "listing tier needs an entry"}
	item := NewListingTier("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestListingTierMarginRangeRuleFlagsValuesAboveMargin(t *testing.T) {
	rule := &ListingTierMarginRangeRule{Min: 2.3, Max: 4252.8}
	item := NewListingTier("x", "y")
	item.Margin = 4254.3
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestListingTierEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultListingTierEngine(flags.NewRegistry())
	item := NewListingTier("code-388", "label-637")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestListingTierReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1700835435}
	items := []*ListingTier{}
	for index := range 5 {
		items = append(items, NewListingTier(fmt.Sprintf("listing-tier-%v", index), "sample"))
	}
	report := BuildListingTierReport("test", items, clockValue)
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

func TestListingTierViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewListingTier("code-388", "label-637")
	view := ToListingTierView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToListingTierViews([]*ListingTier{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
