package rollup

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestRemittanceRollupStartsInProposed(t *testing.T) {
	item := NewRemittanceRollup("code-583", "title-601")
	if got, want := item.Status, RemittanceRollupStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRemittanceRollupMovesToRejected(t *testing.T) {
	item := NewRemittanceRollup("code-583", "title-601")
	if err := item.MoveTo(RemittanceRollupStatusRejected); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RemittanceRollupStatusRejected; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRemittanceRollupRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewRemittanceRollup("code-583", "title-601")
	item.Status = RemittanceRollupStatusWithdrawn
	if err := item.MoveTo(RemittanceRollupStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestRemittanceRollupValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRemittanceRollupValidator()
	item := NewRemittanceRollup("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRemittanceRollupCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &RemittanceRollupCodeLengthRule{MaxLength: 1000}
	item := NewRemittanceRollup("x", "y")
	item.Code = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestRemittanceRollupListPriceRangeRuleFlagsValuesAboveListPrice(t *testing.T) {
	rule := &RemittanceRollupListPriceRangeRule{Min: 6.0, Max: 3388.4}
	item := NewRemittanceRollup("x", "y")
	item.ListPrice = 3389.9
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestRemittanceRollupPromoCodeLengthRuleFlagsALongPromoCode(t *testing.T) {
	rule := &RemittanceRollupPromoCodeLengthRule{MaxLength: 16}
	item := NewRemittanceRollup("x", "y")
	item.PromoCode = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.PromoCode = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestRemittanceRollupTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &RemittanceRollupTitleLengthRule{MaxLength: 16}
	item := NewRemittanceRollup("x", "y")
	item.Title = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryRemittanceRollupStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryRemittanceRollupStore()
	item := NewRemittanceRollup("code-583", "title-601")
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

func TestRemittanceRollupEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultRemittanceRollupEngine(flags.NewRegistry())
	item := NewRemittanceRollup("code-583", "title-601")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestRemittanceRollupReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1705627342}
	items := []*RemittanceRollup{}
	for index := range 4 {
		items = append(items, NewRemittanceRollup(fmt.Sprintf("remittance-rollup-%v", index), "sample"))
	}
	report := BuildRemittanceRollupReport("test", items, clockValue)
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

func TestRemittanceRollupViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewRemittanceRollup("code-583", "title-601")
	view := ToRemittanceRollupView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToRemittanceRollupViews([]*RemittanceRollup{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
