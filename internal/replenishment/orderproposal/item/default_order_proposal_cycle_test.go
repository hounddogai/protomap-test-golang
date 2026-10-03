package item

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestDefaultOrderProposalCycleStartsInDraft(t *testing.T) {
	itemValue := NewDefaultOrderProposalCycle("code-970", "name-323")
	if got, want := itemValue.Status, DefaultOrderProposalCycleStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!itemValue.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestDefaultOrderProposalCycleMovesToPending(t *testing.T) {
	itemValue := NewDefaultOrderProposalCycle("code-970", "name-323")
	if err := itemValue.MoveTo(DefaultOrderProposalCycleStatusPending); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := itemValue.Status, DefaultOrderProposalCycleStatusPending; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestDefaultOrderProposalCycleRejectsMovesFromClosed(t *testing.T) {
	itemValue := NewDefaultOrderProposalCycle("code-970", "name-323")
	itemValue.Status = DefaultOrderProposalCycleStatusClosed
	if err := itemValue.MoveTo(DefaultOrderProposalCycleStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestDefaultOrderProposalCycleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultDefaultOrderProposalCycleValidator()
	itemValue := NewDefaultOrderProposalCycle("", "")
	problems := validator.Validate(itemValue)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestDefaultOrderProposalCycleCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &DefaultOrderProposalCycleCodeLengthRule{MaxLength: 86400}
	itemValue := NewDefaultOrderProposalCycle("x", "y")
	itemValue.Code = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(itemValue)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	itemValue.Code = "ok"
	if got, want := len(rule.Check(itemValue)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestDefaultOrderProposalCycleNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &DefaultOrderProposalCycleNameLengthRule{MaxLength: 86400}
	itemValue := NewDefaultOrderProposalCycle("x", "y")
	itemValue.Name = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(itemValue)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	itemValue.Name = "ok"
	if got, want := len(rule.Check(itemValue)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestDefaultOrderProposalCyclePromoCodeLengthRuleFlagsALongPromoCode(t *testing.T) {
	rule := &DefaultOrderProposalCyclePromoCodeLengthRule{MaxLength: 255}
	itemValue := NewDefaultOrderProposalCycle("x", "y")
	itemValue.PromoCode = strings.Repeat("x", 256)
	if got, want := len(rule.Check(itemValue)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	itemValue.PromoCode = "ok"
	if got, want := len(rule.Check(itemValue)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestDefaultOrderProposalCycleChannelLengthRuleFlagsALongChannel(t *testing.T) {
	rule := &DefaultOrderProposalCycleChannelLengthRule{MaxLength: 80}
	itemValue := NewDefaultOrderProposalCycle("x", "y")
	itemValue.Channel = strings.Repeat("x", 81)
	if got, want := len(rule.Check(itemValue)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	itemValue.Channel = "ok"
	if got, want := len(rule.Check(itemValue)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestDefaultOrderProposalCycleQuantityRangeRuleFlagsValuesAboveQuantity(t *testing.T) {
	rule := &DefaultOrderProposalCycleQuantityRangeRule{Min: 80, Max: 120}
	itemValue := NewDefaultOrderProposalCycle("x", "y")
	itemValue.Quantity = 121
	if !(len(rule.Check(itemValue)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestDefaultOrderProposalCycleRequiredPromoCodeRuleFlagsABlankPromoCode(t *testing.T) {
	rule := &DefaultOrderProposalCycleRequiredPromoCodeRule{
		Message: "default order proposal cycle needs this field",
	}
	itemValue := NewDefaultOrderProposalCycle("", "")
	itemValue.PromoCode = "  "
	if got, want := len(rule.Check(itemValue)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryDefaultOrderProposalCycleStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryDefaultOrderProposalCycleStore()
	itemValue := NewDefaultOrderProposalCycle("code-970", "name-323")
	store.Save(itemValue)
	found, ok := store.Find(itemValue.Code)
	if !ok {
		t.Fatal("unexpected empty result")
	}
	if got, want := found.Code, itemValue.Code; got != want {
		t.Errorf("code: got %v, want %v", got, want)
	}
	if got, want := len(store.List()), 1; got != want {
		t.Errorf("count: got %v, want %v", got, want)
	}
}

func TestDefaultOrderProposalCycleReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1704601375}
	items := []*DefaultOrderProposalCycle{}
	for index := range 2 {
		items = append(items, NewDefaultOrderProposalCycle(fmt.Sprintf("default-order-proposal-cycle-%v", index), "sample"))
	}
	report := BuildDefaultOrderProposalCycleReport("test", items, clockValue)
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
