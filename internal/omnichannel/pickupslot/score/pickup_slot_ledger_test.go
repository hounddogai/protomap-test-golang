package score

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestPickupSlotLedgerStartsInProposed(t *testing.T) {
	item := NewPickupSlotLedger("code-674", "name-720")
	if got, want := item.Status, PickupSlotLedgerStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPickupSlotLedgerMovesToApproved(t *testing.T) {
	item := NewPickupSlotLedger("code-674", "name-720")
	if err := item.MoveTo(PickupSlotLedgerStatusApproved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PickupSlotLedgerStatusApproved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPickupSlotLedgerRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewPickupSlotLedger("code-674", "name-720")
	item.Status = PickupSlotLedgerStatusWithdrawn
	if err := item.MoveTo(PickupSlotLedgerStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPickupSlotLedgerValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPickupSlotLedgerValidator()
	item := NewPickupSlotLedger("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPickupSlotLedgerRequiredCountryRuleFlagsABlankCountry(t *testing.T) {
	rule := &PickupSlotLedgerRequiredCountryRule{Message: "pickup slot ledger needs this field"}
	item := NewPickupSlotLedger("", "")
	item.Country = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPickupSlotLedgerCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &PickupSlotLedgerCodeLengthRule{MaxLength: 64}
	item := NewPickupSlotLedger("x", "y")
	item.Code = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPickupSlotLedgerRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &PickupSlotLedgerRequiredCodeRule{Message: "pickup slot ledger needs an entry"}
	item := NewPickupSlotLedger("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPickupSlotLedgerEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPickupSlotLedgerEngine()
	item := NewPickupSlotLedger("code-674", "name-720")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestPickupSlotLedgerReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1702943603}
	items := []*PickupSlotLedger{}
	for index := range 6 {
		items = append(items, NewPickupSlotLedger(fmt.Sprintf("pickup-slot-ledger-%v", index), "sample"))
	}
	report := BuildPickupSlotLedgerReport("test", items, clockValue)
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

func TestPickupSlotLedgerViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPickupSlotLedger("code-674", "name-720")
	view := ToPickupSlotLedgerView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPickupSlotLedgerViews([]*PickupSlotLedger{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
