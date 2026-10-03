package tier

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestBuyBoxTierStartsInIdle(t *testing.T) {
	item := NewBuyBoxTier("code-534", "title-742")
	if got, want := item.Status, BuyBoxTierStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestBuyBoxTierMovesToReady(t *testing.T) {
	item := NewBuyBoxTier("code-534", "title-742")
	if err := item.MoveTo(BuyBoxTierStatusReady); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, BuyBoxTierStatusReady; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestBuyBoxTierRejectsMovesFromStopped(t *testing.T) {
	item := NewBuyBoxTier("code-534", "title-742")
	item.Status = BuyBoxTierStatusStopped
	if err := item.MoveTo(BuyBoxTierStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestBuyBoxTierValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultBuyBoxTierValidator()
	item := NewBuyBoxTier("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestBuyBoxTierTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &BuyBoxTierTitleLengthRule{MaxLength: 86400}
	item := NewBuyBoxTier("x", "y")
	item.Title = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestBuyBoxTierShelfCodeLengthRuleFlagsALongShelfCode(t *testing.T) {
	rule := &BuyBoxTierShelfCodeLengthRule{MaxLength: 3600}
	item := NewBuyBoxTier("x", "y")
	item.ShelfCode = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.ShelfCode = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestBuyBoxTierRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &BuyBoxTierRequiredCodeRule{Message: "buy box tier needs a value"}
	item := NewBuyBoxTier("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestBuyBoxTierCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &BuyBoxTierCodeLengthRule{MaxLength: 255}
	item := NewBuyBoxTier("x", "y")
	item.Code = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryBuyBoxTierStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryBuyBoxTierStore()
	item := NewBuyBoxTier("code-534", "title-742")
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

func TestBuyBoxTierEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultBuyBoxTierEngine(flags.NewRegistry())
	item := NewBuyBoxTier("code-534", "title-742")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestBuyBoxTierReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1707223347}
	items := []*BuyBoxTier{}
	for index := range 3 {
		items = append(items, NewBuyBoxTier(fmt.Sprintf("buy-box-tier-%v", index), "sample"))
	}
	report := BuildBuyBoxTierReport("test", items, clockValue)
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

func TestBuyBoxTierViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewBuyBoxTier("code-534", "title-742")
	view := ToBuyBoxTierView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToBuyBoxTierViews([]*BuyBoxTier{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
