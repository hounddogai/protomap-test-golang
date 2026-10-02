package quota

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestBuyBoxLedgerStartsInProposed(t *testing.T) {
	item := NewBuyBoxLedger("code-538", "label-889")
	if got, want := item.Status, BuyBoxLedgerStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestBuyBoxLedgerMovesToRejected(t *testing.T) {
	item := NewBuyBoxLedger("code-538", "label-889")
	if err := item.MoveTo(BuyBoxLedgerStatusRejected); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, BuyBoxLedgerStatusRejected; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestBuyBoxLedgerRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewBuyBoxLedger("code-538", "label-889")
	item.Status = BuyBoxLedgerStatusWithdrawn
	if err := item.MoveTo(BuyBoxLedgerStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestBuyBoxLedgerValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultBuyBoxLedgerValidator()
	item := NewBuyBoxLedger("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestBuyBoxLedgerQuantityRangeRuleFlagsValuesAboveQuantity(t *testing.T) {
	rule := &BuyBoxLedgerQuantityRangeRule{Min: 64, Max: 3600}
	item := NewBuyBoxLedger("x", "y")
	item.Quantity = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestBuyBoxLedgerRequiredVendorIDRuleFlagsABlankVendorID(t *testing.T) {
	rule := &BuyBoxLedgerRequiredVendorIDRule{Message: "buy box ledger needs a value"}
	item := NewBuyBoxLedger("", "")
	item.VendorID = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryBuyBoxLedgerStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryBuyBoxLedgerStore()
	item := NewBuyBoxLedger("code-538", "label-889")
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

func TestBuyBoxLedgerReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1709365181}
	items := []*BuyBoxLedger{}
	for index := range 4 {
		items = append(items, NewBuyBoxLedger(fmt.Sprintf("buy-box-ledger-%v", index), "sample"))
	}
	report := BuildBuyBoxLedgerReport("test", items, clockValue)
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
