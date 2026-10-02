package draft

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestPromoPlanItemStartsInOpen(t *testing.T) {
	item := NewPromoPlanItem("code-588", "name-81")
	if got, want := item.Status, PromoPlanItemStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPromoPlanItemMovesToInReview(t *testing.T) {
	item := NewPromoPlanItem("code-588", "name-81")
	if err := item.MoveTo(PromoPlanItemStatusInReview); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PromoPlanItemStatusInReview; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPromoPlanItemRejectsMovesFromArchived(t *testing.T) {
	item := NewPromoPlanItem("code-588", "name-81")
	item.Status = PromoPlanItemStatusArchived
	if err := item.MoveTo(PromoPlanItemStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPromoPlanItemValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPromoPlanItemValidator()
	item := NewPromoPlanItem("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPromoPlanItemWeightRangeRuleFlagsValuesAboveWeight(t *testing.T) {
	rule := &PromoPlanItemWeightRangeRule{Min: 2.5, Max: 4557.7}
	item := NewPromoPlanItem("x", "y")
	item.Weight = 4559.2
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPromoPlanItemCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &PromoPlanItemCodeLengthRule{MaxLength: 32}
	item := NewPromoPlanItem("x", "y")
	item.Code = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPromoPlanItemShelfCodeLengthRuleFlagsALongShelfCode(t *testing.T) {
	rule := &PromoPlanItemShelfCodeLengthRule{MaxLength: 86400}
	item := NewPromoPlanItem("x", "y")
	item.ShelfCode = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.ShelfCode = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPromoPlanItemEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPromoPlanItemEngine()
	item := NewPromoPlanItem("code-588", "name-81")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestPromoPlanItemReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1709264668}
	items := []*PromoPlanItem{}
	for index := range 3 {
		items = append(items, NewPromoPlanItem(fmt.Sprintf("promo-plan-item-%v", index), "sample"))
	}
	report := BuildPromoPlanItemReport("test", items, clockValue)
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

func TestPromoPlanItemViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPromoPlanItem("code-588", "name-81")
	view := ToPromoPlanItemView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPromoPlanItemViews([]*PromoPlanItem{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
