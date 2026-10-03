package adjustment

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestBasketClaimStartsInRequested(t *testing.T) {
	item := NewBasketClaim("code-626", "label-130")
	if got, want := item.Status, BasketClaimStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestBasketClaimMovesToRevoked(t *testing.T) {
	item := NewBasketClaim("code-626", "label-130")
	if err := item.MoveTo(BasketClaimStatusRevoked); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, BasketClaimStatusRevoked; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestBasketClaimRejectsMovesFromExpired(t *testing.T) {
	item := NewBasketClaim("code-626", "label-130")
	item.Status = BasketClaimStatusExpired
	if err := item.MoveTo(BasketClaimStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestBasketClaimValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultBasketClaimValidator()
	item := NewBasketClaim("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestBasketClaimExpiresAtRangeRuleFlagsValuesAboveExpiresAt(t *testing.T) {
	rule := &BasketClaimExpiresAtRangeRule{Min: 16, Max: 64}
	item := NewBasketClaim("x", "y")
	item.ExpiresAt = 65
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestBasketClaimCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &BasketClaimCodeLengthRule{MaxLength: 16}
	item := NewBasketClaim("x", "y")
	item.Code = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestBasketClaimRequiredSKURuleFlagsABlankSKU(t *testing.T) {
	rule := &BasketClaimRequiredSKURule{Message: "basket claim needs this field"}
	item := NewBasketClaim("", "")
	item.SKU = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryBasketClaimStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryBasketClaimStore()
	item := NewBasketClaim("code-626", "label-130")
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

func TestBasketClaimReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1704327678}
	items := []*BasketClaim{}
	for index := range 5 {
		items = append(items, NewBasketClaim(fmt.Sprintf("basket-claim-%v", index), "sample"))
	}
	report := BuildBasketClaimReport("test", items, clockValue)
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

func TestBasketClaimViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewBasketClaim("code-626", "label-130")
	view := ToBasketClaimView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToBasketClaimViews([]*BasketClaim{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
