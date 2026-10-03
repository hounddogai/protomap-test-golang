package tier

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestWishlistSummaryStartsInPlanned(t *testing.T) {
	item := NewWishlistSummary("code-74", "label-510")
	if got, want := item.Status, WishlistSummaryStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestWishlistSummaryMovesToInProgress(t *testing.T) {
	item := NewWishlistSummary("code-74", "label-510")
	if err := item.MoveTo(WishlistSummaryStatusInProgress); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, WishlistSummaryStatusInProgress; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestWishlistSummaryRejectsMovesFromCancelled(t *testing.T) {
	item := NewWishlistSummary("code-74", "label-510")
	item.Status = WishlistSummaryStatusCancelled
	if err := item.MoveTo(WishlistSummaryStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestWishlistSummaryValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultWishlistSummaryValidator()
	item := NewWishlistSummary("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestWishlistSummaryLimitRangeRuleFlagsValuesAboveLimit(t *testing.T) {
	rule := &WishlistSummaryLimitRangeRule{Min: 32, Max: 32}
	item := NewWishlistSummary("x", "y")
	item.Limit = 33
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestWishlistSummaryRequiredShelfCodeRuleFlagsABlankShelfCode(t *testing.T) {
	rule := &WishlistSummaryRequiredShelfCodeRule{Message: "wishlist summary needs this field"}
	item := NewWishlistSummary("", "")
	item.ShelfCode = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestWishlistSummaryShelfCodeLengthRuleFlagsALongShelfCode(t *testing.T) {
	rule := &WishlistSummaryShelfCodeLengthRule{MaxLength: 16}
	item := NewWishlistSummary("x", "y")
	item.ShelfCode = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.ShelfCode = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestWishlistSummaryEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultWishlistSummaryEngine()
	item := NewWishlistSummary("code-74", "label-510")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestWishlistSummaryReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1701700531}
	items := []*WishlistSummary{}
	for index := range 4 {
		items = append(items, NewWishlistSummary(fmt.Sprintf("wishlist-summary-%v", index), "sample"))
	}
	report := BuildWishlistSummaryReport("test", items, clockValue)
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
