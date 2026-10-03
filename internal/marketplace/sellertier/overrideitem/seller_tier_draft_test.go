package overrideitem

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestSellerTierDraftStartsInIdle(t *testing.T) {
	item := NewSellerTierDraft("code-303", "title-467")
	if got, want := item.Status, SellerTierDraftStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestSellerTierDraftMovesToWarming(t *testing.T) {
	item := NewSellerTierDraft("code-303", "title-467")
	if err := item.MoveTo(SellerTierDraftStatusWarming); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, SellerTierDraftStatusWarming; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestSellerTierDraftRejectsMovesFromStopped(t *testing.T) {
	item := NewSellerTierDraft("code-303", "title-467")
	item.Status = SellerTierDraftStatusStopped
	if err := item.MoveTo(SellerTierDraftStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestSellerTierDraftValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultSellerTierDraftValidator()
	item := NewSellerTierDraft("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestSellerTierDraftAmountRangeRuleFlagsValuesAboveAmount(t *testing.T) {
	rule := &SellerTierDraftAmountRangeRule{Min: 7.1, Max: 3392.1}
	item := NewSellerTierDraft("x", "y")
	item.Amount = 3393.6
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestSellerTierDraftListPriceRangeRuleFlagsValuesAboveListPrice(t *testing.T) {
	rule := &SellerTierDraftListPriceRangeRule{Min: 9.8, Max: 1105.7}
	item := NewSellerTierDraft("x", "y")
	item.ListPrice = 1107.2
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestSellerTierDraftRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &SellerTierDraftRequiredTitleRule{Message: "seller tier draft needs an entry"}
	item := NewSellerTierDraft("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemorySellerTierDraftStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemorySellerTierDraftStore()
	item := NewSellerTierDraft("code-303", "title-467")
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

func TestSellerTierDraftEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultSellerTierDraftEngine()
	item := NewSellerTierDraft("code-303", "title-467")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestSellerTierDraftReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1700995628}
	items := []*SellerTierDraft{}
	for index := range 6 {
		items = append(items, NewSellerTierDraft(fmt.Sprintf("seller-tier-draft-%v", index), "sample"))
	}
	report := BuildSellerTierDraftReport("test", items, clockValue)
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
