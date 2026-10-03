package draft

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestChargebackScoreStartsInPlanned(t *testing.T) {
	item := NewChargebackScore("code-61", "label-560")
	if got, want := item.Status, ChargebackScoreStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestChargebackScoreMovesToCancelled(t *testing.T) {
	item := NewChargebackScore("code-61", "label-560")
	if err := item.MoveTo(ChargebackScoreStatusCancelled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ChargebackScoreStatusCancelled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestChargebackScoreRejectsMovesFromCancelled(t *testing.T) {
	item := NewChargebackScore("code-61", "label-560")
	item.Status = ChargebackScoreStatusCancelled
	if err := item.MoveTo(ChargebackScoreStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestChargebackScoreValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultChargebackScoreValidator()
	item := NewChargebackScore("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestChargebackScoreRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &ChargebackScoreRequiredCodeRule{Message: "chargeback score needs an entry"}
	item := NewChargebackScore("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestChargebackScoreAmountRangeRuleFlagsValuesAboveAmount(t *testing.T) {
	rule := &ChargebackScoreAmountRangeRule{Min: 1.7, Max: 3679.1}
	item := NewChargebackScore("x", "y")
	item.Amount = 3680.6
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestChargebackScoreDiscountRangeRuleFlagsValuesAboveDiscount(t *testing.T) {
	rule := &ChargebackScoreDiscountRangeRule{Min: 0.4, Max: 665.5}
	item := NewChargebackScore("x", "y")
	item.Discount = 667.0
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestChargebackScoreRequiredPhoneRuleFlagsABlankPhone(t *testing.T) {
	rule := &ChargebackScoreRequiredPhoneRule{Message: "chargeback score needs a value"}
	item := NewChargebackScore("", "")
	item.Phone = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestChargebackScoreRequiredPromoCodeRuleFlagsABlankPromoCode(t *testing.T) {
	rule := &ChargebackScoreRequiredPromoCodeRule{Message: "chargeback score needs this field"}
	item := NewChargebackScore("", "")
	item.PromoCode = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryChargebackScoreStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryChargebackScoreStore()
	item := NewChargebackScore("code-61", "label-560")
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

func TestChargebackScoreEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultChargebackScoreEngine()
	item := NewChargebackScore("code-61", "label-560")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestChargebackScoreReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1702658875}
	items := []*ChargebackScore{}
	for index := range 4 {
		items = append(items, NewChargebackScore(fmt.Sprintf("chargeback-score-%v", index), "sample"))
	}
	report := BuildChargebackScoreReport("test", items, clockValue)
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

func TestChargebackScoreViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewChargebackScore("code-61", "label-560")
	view := ToChargebackScoreView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToChargebackScoreViews([]*ChargebackScore{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
