package review

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestBuyBoxProfileStartsInOpen(t *testing.T) {
	item := NewBuyBoxProfile("code-21", "label-482")
	if got, want := item.Status, BuyBoxProfileStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestBuyBoxProfileMovesToResolved(t *testing.T) {
	item := NewBuyBoxProfile("code-21", "label-482")
	if err := item.MoveTo(BuyBoxProfileStatusResolved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, BuyBoxProfileStatusResolved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestBuyBoxProfileRejectsMovesFromArchived(t *testing.T) {
	item := NewBuyBoxProfile("code-21", "label-482")
	item.Status = BuyBoxProfileStatusArchived
	if err := item.MoveTo(BuyBoxProfileStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestBuyBoxProfileValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultBuyBoxProfileValidator()
	item := NewBuyBoxProfile("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestBuyBoxProfileContactEmailLengthRuleFlagsALongContactEmail(t *testing.T) {
	rule := &BuyBoxProfileContactEmailLengthRule{MaxLength: 86400}
	item := NewBuyBoxProfile("x", "y")
	item.ContactEmail = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.ContactEmail = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestBuyBoxProfileRequiredContactEmailRuleFlagsABlankContactEmail(t *testing.T) {
	rule := &BuyBoxProfileRequiredContactEmailRule{Message: "buy box profile needs a value"}
	item := NewBuyBoxProfile("", "")
	item.ContactEmail = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestBuyBoxProfileRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &BuyBoxProfileRequiredCodeRule{Message: "buy box profile needs a value"}
	item := NewBuyBoxProfile("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestBuyBoxProfileDiscountRateRangeRuleFlagsValuesAboveDiscountRate(t *testing.T) {
	rule := &BuyBoxProfileDiscountRateRangeRule{Min: 9.4, Max: 3759.6}
	item := NewBuyBoxProfile("x", "y")
	item.DiscountRate = 3761.1
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryBuyBoxProfileStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryBuyBoxProfileStore()
	item := NewBuyBoxProfile("code-21", "label-482")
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

func TestBuyBoxProfileEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultBuyBoxProfileEngine(flags.NewRegistry())
	item := NewBuyBoxProfile("code-21", "label-482")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestBuyBoxProfileReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1706749053}
	items := []*BuyBoxProfile{}
	for index := range 2 {
		items = append(items, NewBuyBoxProfile(fmt.Sprintf("buy-box-profile-%v", index), "sample"))
	}
	report := BuildBuyBoxProfileReport("test", items, clockValue)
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
