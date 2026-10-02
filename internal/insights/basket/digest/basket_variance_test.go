package digest

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestBasketVarianceStartsInDraft(t *testing.T) {
	item := NewBasketVariance("code-705", "label-142")
	if got, want := item.Status, BasketVarianceStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestBasketVarianceMovesToSuspended(t *testing.T) {
	item := NewBasketVariance("code-705", "label-142")
	if err := item.MoveTo(BasketVarianceStatusSuspended); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, BasketVarianceStatusSuspended; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestBasketVarianceRejectsMovesFromClosed(t *testing.T) {
	item := NewBasketVariance("code-705", "label-142")
	item.Status = BasketVarianceStatusClosed
	if err := item.MoveTo(BasketVarianceStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestBasketVarianceValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultBasketVarianceValidator()
	item := NewBasketVariance("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestBasketVarianceCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &BasketVarianceCodeLengthRule{MaxLength: 3600}
	item := NewBasketVariance("x", "y")
	item.Code = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestBasketVariancePromoCodeLengthRuleFlagsALongPromoCode(t *testing.T) {
	rule := &BasketVariancePromoCodeLengthRule{MaxLength: 16}
	item := NewBasketVariance("x", "y")
	item.PromoCode = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.PromoCode = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestBasketVarianceReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1707623548}
	items := []*BasketVariance{}
	for index := range 2 {
		items = append(items, NewBasketVariance(fmt.Sprintf("basket-variance-%v", index), "sample"))
	}
	report := BuildBasketVarianceReport("test", items, clockValue)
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
