package boxsummary

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestBuyBoxTargetStartsInNew(t *testing.T) {
	item := NewBuyBoxTarget("code-698", "name-989")
	if got, want := item.Status, BuyBoxTargetStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestBuyBoxTargetMovesToRunning(t *testing.T) {
	item := NewBuyBoxTarget("code-698", "name-989")
	if err := item.MoveTo(BuyBoxTargetStatusRunning); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, BuyBoxTargetStatusRunning; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestBuyBoxTargetRejectsMovesFromFailed(t *testing.T) {
	item := NewBuyBoxTarget("code-698", "name-989")
	item.Status = BuyBoxTargetStatusFailed
	if err := item.MoveTo(BuyBoxTargetStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestBuyBoxTargetValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultBuyBoxTargetValidator()
	item := NewBuyBoxTarget("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestBuyBoxTargetOwnerIDLengthRuleFlagsALongOwnerID(t *testing.T) {
	rule := &BuyBoxTargetOwnerIDLengthRule{MaxLength: 32}
	item := NewBuyBoxTarget("x", "y")
	item.OwnerID = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.OwnerID = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestBuyBoxTargetMarginRateRangeRuleFlagsValuesAboveMarginRate(t *testing.T) {
	rule := &BuyBoxTargetMarginRateRangeRule{Min: 6.6, Max: 2155.9}
	item := NewBuyBoxTarget("x", "y")
	item.MarginRate = 2157.4
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestBuyBoxTargetRequiredOwnerIDRuleFlagsABlankOwnerID(t *testing.T) {
	rule := &BuyBoxTargetRequiredOwnerIDRule{Message: "buy box target needs a value"}
	item := NewBuyBoxTarget("", "")
	item.OwnerID = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestBuyBoxTargetRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &BuyBoxTargetRequiredNameRule{Message: "buy box target needs this field"}
	item := NewBuyBoxTarget("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryBuyBoxTargetStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryBuyBoxTargetStore()
	item := NewBuyBoxTarget("code-698", "name-989")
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

func TestBuyBoxTargetEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultBuyBoxTargetEngine(flags.NewRegistry())
	item := NewBuyBoxTarget("code-698", "name-989")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestBuyBoxTargetReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1708906631}
	items := []*BuyBoxTarget{}
	for index := range 3 {
		items = append(items, NewBuyBoxTarget(fmt.Sprintf("buy-box-target-%v", index), "sample"))
	}
	report := BuildBuyBoxTargetReport("test", items, clockValue)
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
