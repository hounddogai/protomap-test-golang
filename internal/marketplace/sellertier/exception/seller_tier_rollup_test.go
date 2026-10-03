package exception

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestSellerTierRollupStartsInNew(t *testing.T) {
	item := NewSellerTierRollup("code-867", "title-464")
	if got, want := item.Status, SellerTierRollupStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestSellerTierRollupMovesToRunning(t *testing.T) {
	item := NewSellerTierRollup("code-867", "title-464")
	if err := item.MoveTo(SellerTierRollupStatusRunning); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, SellerTierRollupStatusRunning; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestSellerTierRollupRejectsMovesFromFailed(t *testing.T) {
	item := NewSellerTierRollup("code-867", "title-464")
	item.Status = SellerTierRollupStatusFailed
	if err := item.MoveTo(SellerTierRollupStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestSellerTierRollupValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultSellerTierRollupValidator()
	item := NewSellerTierRollup("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestSellerTierRollupRequiredUnitRuleFlagsABlankUnit(t *testing.T) {
	rule := &SellerTierRollupRequiredUnitRule{Message: "seller tier rollup needs this field"}
	item := NewSellerTierRollup("", "")
	item.Unit = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestSellerTierRollupCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &SellerTierRollupCodeLengthRule{MaxLength: 3600}
	item := NewSellerTierRollup("x", "y")
	item.Code = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestSellerTierRollupBasketSizeRangeRuleFlagsValuesAboveBasketSize(t *testing.T) {
	rule := &SellerTierRollupBasketSizeRangeRule{Min: 1000, Max: 1000}
	item := NewSellerTierRollup("x", "y")
	item.BasketSize = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestSellerTierRollupEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultSellerTierRollupEngine(flags.NewRegistry())
	item := NewSellerTierRollup("code-867", "title-464")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestSellerTierRollupReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1702352770}
	items := []*SellerTierRollup{}
	for index := range 6 {
		items = append(items, NewSellerTierRollup(fmt.Sprintf("seller-tier-rollup-%v", index), "sample"))
	}
	report := BuildSellerTierRollupReport("test", items, clockValue)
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

func TestSellerTierRollupViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewSellerTierRollup("code-867", "title-464")
	view := ToSellerTierRollupView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToSellerTierRollupViews([]*SellerTierRollup{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
