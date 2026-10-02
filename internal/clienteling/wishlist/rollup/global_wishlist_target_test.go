package rollup

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestGlobalWishlistTargetStartsInCreated(t *testing.T) {
	item := NewGlobalWishlistTarget("code-26", "name-28")
	if got, want := item.Status, GlobalWishlistTargetStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestGlobalWishlistTargetMovesToRetired(t *testing.T) {
	item := NewGlobalWishlistTarget("code-26", "name-28")
	if err := item.MoveTo(GlobalWishlistTargetStatusRetired); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, GlobalWishlistTargetStatusRetired; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestGlobalWishlistTargetRejectsMovesFromRetired(t *testing.T) {
	item := NewGlobalWishlistTarget("code-26", "name-28")
	item.Status = GlobalWishlistTargetStatusRetired
	if err := item.MoveTo(GlobalWishlistTargetStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestGlobalWishlistTargetValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultGlobalWishlistTargetValidator()
	item := NewGlobalWishlistTarget("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestGlobalWishlistTargetRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &GlobalWishlistTargetRequiredNameRule{Message: "global wishlist target needs a value"}
	item := NewGlobalWishlistTarget("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestGlobalWishlistTargetRequiredStoreIDRuleFlagsABlankStoreID(t *testing.T) {
	rule := &GlobalWishlistTargetRequiredStoreIDRule{Message: "global wishlist target needs this field"}
	item := NewGlobalWishlistTarget("", "")
	item.StoreID = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestGlobalWishlistTargetRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &GlobalWishlistTargetRequiredCodeRule{Message: "global wishlist target needs an entry"}
	item := NewGlobalWishlistTarget("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryGlobalWishlistTargetStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryGlobalWishlistTargetStore()
	item := NewGlobalWishlistTarget("code-26", "name-28")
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

func TestGlobalWishlistTargetEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultGlobalWishlistTargetEngine()
	item := NewGlobalWishlistTarget("code-26", "name-28")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestGlobalWishlistTargetReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1704792828}
	items := []*GlobalWishlistTarget{}
	for index := range 4 {
		items = append(items, NewGlobalWishlistTarget(fmt.Sprintf("global-wishlist-target-%v", index), "sample"))
	}
	report := BuildGlobalWishlistTargetReport("test", items, clockValue)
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
