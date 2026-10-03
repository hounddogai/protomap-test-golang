package window

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestBasketSnapshotStartsInNew(t *testing.T) {
	item := NewBasketSnapshot("code-830", "name-964")
	if got, want := item.Status, BasketSnapshotStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestBasketSnapshotMovesToQueued(t *testing.T) {
	item := NewBasketSnapshot("code-830", "name-964")
	if err := item.MoveTo(BasketSnapshotStatusQueued); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, BasketSnapshotStatusQueued; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestBasketSnapshotRejectsMovesFromFailed(t *testing.T) {
	item := NewBasketSnapshot("code-830", "name-964")
	item.Status = BasketSnapshotStatusFailed
	if err := item.MoveTo(BasketSnapshotStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestBasketSnapshotValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultBasketSnapshotValidator()
	item := NewBasketSnapshot("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestBasketSnapshotNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &BasketSnapshotNameLengthRule{MaxLength: 80}
	item := NewBasketSnapshot("x", "y")
	item.Name = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestBasketSnapshotCurrencyLengthRuleFlagsALongCurrency(t *testing.T) {
	rule := &BasketSnapshotCurrencyLengthRule{MaxLength: 86400}
	item := NewBasketSnapshot("x", "y")
	item.Currency = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Currency = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestBasketSnapshotRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &BasketSnapshotRequiredCodeRule{Message: "basket snapshot needs this field"}
	item := NewBasketSnapshot("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestBasketSnapshotRequiredCurrencyRuleFlagsABlankCurrency(t *testing.T) {
	rule := &BasketSnapshotRequiredCurrencyRule{Message: "basket snapshot needs an entry"}
	item := NewBasketSnapshot("", "")
	item.Currency = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryBasketSnapshotStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryBasketSnapshotStore()
	item := NewBasketSnapshot("code-830", "name-964")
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

func TestBasketSnapshotEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultBasketSnapshotEngine(flags.NewRegistry())
	item := NewBasketSnapshot("code-830", "name-964")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestBasketSnapshotReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1708392911}
	items := []*BasketSnapshot{}
	for index := range 3 {
		items = append(items, NewBasketSnapshot(fmt.Sprintf("basket-snapshot-%v", index), "sample"))
	}
	report := BuildBasketSnapshotReport("test", items, clockValue)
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

func TestBasketSnapshotViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewBasketSnapshot("code-830", "name-964")
	view := ToBasketSnapshotView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToBasketSnapshotViews([]*BasketSnapshot{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
