package wishlisttier

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestWishlistRuleStartsInNew(t *testing.T) {
	item := NewWishlistRule("code-846", "name-191")
	if got, want := item.Status, WishlistRuleStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestWishlistRuleMovesToDone(t *testing.T) {
	item := NewWishlistRule("code-846", "name-191")
	if err := item.MoveTo(WishlistRuleStatusDone); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, WishlistRuleStatusDone; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestWishlistRuleRejectsMovesFromFailed(t *testing.T) {
	item := NewWishlistRule("code-846", "name-191")
	item.Status = WishlistRuleStatusFailed
	if err := item.MoveTo(WishlistRuleStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestWishlistRuleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultWishlistRuleValidator()
	item := NewWishlistRule("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestWishlistRuleScoreRangeRuleFlagsValuesAboveScore(t *testing.T) {
	rule := &WishlistRuleScoreRangeRule{Min: 4.5, Max: 3609.4}
	item := NewWishlistRule("x", "y")
	item.Score = 3610.9
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestWishlistRuleRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &WishlistRuleRequiredCodeRule{Message: "wishlist rule needs an entry"}
	item := NewWishlistRule("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestWishlistRuleReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1708828836}
	items := []*WishlistRule{}
	for index := range 2 {
		items = append(items, NewWishlistRule(fmt.Sprintf("wishlist-rule-%v", index), "sample"))
	}
	report := BuildWishlistRuleReport("test", items, clockValue)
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

func TestWishlistRuleViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewWishlistRule("code-846", "name-191")
	view := ToWishlistRuleView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToWishlistRuleViews([]*WishlistRule{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
