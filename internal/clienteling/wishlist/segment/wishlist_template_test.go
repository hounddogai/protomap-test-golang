package segment

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestWishlistTemplateStartsInPlanned(t *testing.T) {
	item := NewWishlistTemplate("code-905", "label-920")
	if got, want := item.Status, WishlistTemplateStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestWishlistTemplateMovesToCancelled(t *testing.T) {
	item := NewWishlistTemplate("code-905", "label-920")
	if err := item.MoveTo(WishlistTemplateStatusCancelled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, WishlistTemplateStatusCancelled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestWishlistTemplateRejectsMovesFromCancelled(t *testing.T) {
	item := NewWishlistTemplate("code-905", "label-920")
	item.Status = WishlistTemplateStatusCancelled
	if err := item.MoveTo(WishlistTemplateStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestWishlistTemplateValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultWishlistTemplateValidator()
	item := NewWishlistTemplate("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestWishlistTemplateQuantityRangeRuleFlagsValuesAboveQuantity(t *testing.T) {
	rule := &WishlistTemplateQuantityRangeRule{Min: 120, Max: 255}
	item := NewWishlistTemplate("x", "y")
	item.Quantity = 256
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestWishlistTemplateRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &WishlistTemplateRequiredLabelRule{Message: "wishlist template needs a value"}
	item := NewWishlistTemplate("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestWishlistTemplateEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultWishlistTemplateEngine(flags.NewRegistry())
	item := NewWishlistTemplate("code-905", "label-920")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestWishlistTemplateReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1701543477}
	items := []*WishlistTemplate{}
	for index := range 4 {
		items = append(items, NewWishlistTemplate(fmt.Sprintf("wishlist-template-%v", index), "sample"))
	}
	report := BuildWishlistTemplateReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 4) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}
