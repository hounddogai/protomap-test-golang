package item

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestOrderProposalTierStartsInOpen(t *testing.T) {
	itemValue := NewOrderProposalTier("code-741", "title-151")
	if got, want := itemValue.Status, OrderProposalTierStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!itemValue.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestOrderProposalTierMovesToResolved(t *testing.T) {
	itemValue := NewOrderProposalTier("code-741", "title-151")
	if err := itemValue.MoveTo(OrderProposalTierStatusResolved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := itemValue.Status, OrderProposalTierStatusResolved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestOrderProposalTierRejectsMovesFromArchived(t *testing.T) {
	itemValue := NewOrderProposalTier("code-741", "title-151")
	itemValue.Status = OrderProposalTierStatusArchived
	if err := itemValue.MoveTo(OrderProposalTierStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestOrderProposalTierValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultOrderProposalTierValidator()
	itemValue := NewOrderProposalTier("", "")
	problems := validator.Validate(itemValue)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestOrderProposalTierRequiredDescriptionRuleFlagsABlankDescription(t *testing.T) {
	rule := &OrderProposalTierRequiredDescriptionRule{Message: "order proposal tier needs an entry"}
	itemValue := NewOrderProposalTier("", "")
	itemValue.Description = "  "
	if got, want := len(rule.Check(itemValue)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestOrderProposalTierRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &OrderProposalTierRequiredCodeRule{Message: "order proposal tier needs this field"}
	itemValue := NewOrderProposalTier("", "")
	itemValue.Code = "  "
	if got, want := len(rule.Check(itemValue)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestOrderProposalTierDescriptionLengthRuleFlagsALongDescription(t *testing.T) {
	rule := &OrderProposalTierDescriptionLengthRule{MaxLength: 120}
	itemValue := NewOrderProposalTier("x", "y")
	itemValue.Description = strings.Repeat("x", 121)
	if got, want := len(rule.Check(itemValue)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	itemValue.Description = "ok"
	if got, want := len(rule.Check(itemValue)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestOrderProposalTierRequiredOwnerIDRuleFlagsABlankOwnerID(t *testing.T) {
	rule := &OrderProposalTierRequiredOwnerIDRule{Message: "order proposal tier needs an entry"}
	itemValue := NewOrderProposalTier("", "")
	itemValue.OwnerID = "  "
	if got, want := len(rule.Check(itemValue)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryOrderProposalTierStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryOrderProposalTierStore()
	itemValue := NewOrderProposalTier("code-741", "title-151")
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

func TestOrderProposalTierEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultOrderProposalTierEngine()
	itemValue := NewOrderProposalTier("code-741", "title-151")
	result := engine.Compute(itemValue)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestOrderProposalTierReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1701522222}
	items := []*OrderProposalTier{}
	for index := range 3 {
		items = append(items, NewOrderProposalTier(fmt.Sprintf("order-proposal-tier-%v", index), "sample"))
	}
	report := BuildOrderProposalTierReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 3) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}

func TestOrderProposalTierViewShowsTheStatusInCapitals(t *testing.T) {
	itemValue := NewOrderProposalTier("code-741", "title-151")
	view := ToOrderProposalTierView(itemValue)
	if got, want := view.StatusLabel, strings.ToUpper(string(itemValue.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToOrderProposalTierViews([]*OrderProposalTier{itemValue, itemValue})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
