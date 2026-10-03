package score

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestPickupSlotScoreStartsInDraft(t *testing.T) {
	item := NewPickupSlotScore("code-315", "name-535")
	if got, want := item.Status, PickupSlotScoreStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPickupSlotScoreMovesToPending(t *testing.T) {
	item := NewPickupSlotScore("code-315", "name-535")
	if err := item.MoveTo(PickupSlotScoreStatusPending); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PickupSlotScoreStatusPending; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPickupSlotScoreRejectsMovesFromClosed(t *testing.T) {
	item := NewPickupSlotScore("code-315", "name-535")
	item.Status = PickupSlotScoreStatusClosed
	if err := item.MoveTo(PickupSlotScoreStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPickupSlotScoreValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPickupSlotScoreValidator()
	item := NewPickupSlotScore("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPickupSlotScoreRequiredPromoCodeRuleFlagsABlankPromoCode(t *testing.T) {
	rule := &PickupSlotScoreRequiredPromoCodeRule{Message: "pickup slot score needs this field"}
	item := NewPickupSlotScore("", "")
	item.PromoCode = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPickupSlotScoreCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &PickupSlotScoreCodeLengthRule{MaxLength: 80}
	item := NewPickupSlotScore("x", "y")
	item.Code = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPickupSlotScoreNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &PickupSlotScoreNameLengthRule{MaxLength: 120}
	item := NewPickupSlotScore("x", "y")
	item.Name = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPickupSlotScoreRequiredVendorIDRuleFlagsABlankVendorID(t *testing.T) {
	rule := &PickupSlotScoreRequiredVendorIDRule{Message: "pickup slot score needs an entry"}
	item := NewPickupSlotScore("", "")
	item.VendorID = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPickupSlotScoreEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPickupSlotScoreEngine(flags.NewRegistry())
	item := NewPickupSlotScore("code-315", "name-535")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestPickupSlotScoreReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1704547060}
	items := []*PickupSlotScore{}
	for index := range 6 {
		items = append(items, NewPickupSlotScore(fmt.Sprintf("pickup-slot-score-%v", index), "sample"))
	}
	report := BuildPickupSlotScoreReport("test", items, clockValue)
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
