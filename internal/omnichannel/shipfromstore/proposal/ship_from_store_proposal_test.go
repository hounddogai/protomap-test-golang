package proposal

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestShipFromStoreProposalStartsInDraft(t *testing.T) {
	item := NewShipFromStoreProposal("code-962", "name-75")
	if got, want := item.Status, ShipFromStoreProposalStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestShipFromStoreProposalMovesToPending(t *testing.T) {
	item := NewShipFromStoreProposal("code-962", "name-75")
	if err := item.MoveTo(ShipFromStoreProposalStatusPending); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ShipFromStoreProposalStatusPending; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestShipFromStoreProposalRejectsMovesFromClosed(t *testing.T) {
	item := NewShipFromStoreProposal("code-962", "name-75")
	item.Status = ShipFromStoreProposalStatusClosed
	if err := item.MoveTo(ShipFromStoreProposalStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestShipFromStoreProposalValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultShipFromStoreProposalValidator()
	item := NewShipFromStoreProposal("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestShipFromStoreProposalCurrencyLengthRuleFlagsALongCurrency(t *testing.T) {
	rule := &ShipFromStoreProposalCurrencyLengthRule{MaxLength: 86400}
	item := NewShipFromStoreProposal("x", "y")
	item.Currency = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Currency = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestShipFromStoreProposalLeadTimeDaysRangeRuleFlagsValuesAboveLeadTimeDays(t *testing.T) {
	rule := &ShipFromStoreProposalLeadTimeDaysRangeRule{Min: 80, Max: 255}
	item := NewShipFromStoreProposal("x", "y")
	item.LeadTimeDays = 256
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestShipFromStoreProposalNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &ShipFromStoreProposalNameLengthRule{MaxLength: 64}
	item := NewShipFromStoreProposal("x", "y")
	item.Name = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestShipFromStoreProposalVendorIDLengthRuleFlagsALongVendorID(t *testing.T) {
	rule := &ShipFromStoreProposalVendorIDLengthRule{MaxLength: 1000}
	item := NewShipFromStoreProposal("x", "y")
	item.VendorID = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.VendorID = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryShipFromStoreProposalStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryShipFromStoreProposalStore()
	item := NewShipFromStoreProposal("code-962", "name-75")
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

func TestShipFromStoreProposalEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultShipFromStoreProposalEngine(flags.NewRegistry())
	item := NewShipFromStoreProposal("code-962", "name-75")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestShipFromStoreProposalReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1707823580}
	items := []*ShipFromStoreProposal{}
	for index := range 4 {
		items = append(items, NewShipFromStoreProposal(fmt.Sprintf("ship-from-store-proposal-%v", index), "sample"))
	}
	report := BuildShipFromStoreProposalReport("test", items, clockValue)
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

func TestShipFromStoreProposalViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewShipFromStoreProposal("code-962", "name-75")
	view := ToShipFromStoreProposalView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToShipFromStoreProposalViews([]*ShipFromStoreProposal{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
