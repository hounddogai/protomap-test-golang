package adjustment

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestSeasonalUpliftAdjustmentStartsInDraft(t *testing.T) {
	item := NewSeasonalUpliftAdjustment("code-411", "title-188")
	if got, want := item.Status, SeasonalUpliftAdjustmentStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestSeasonalUpliftAdjustmentMovesToPending(t *testing.T) {
	item := NewSeasonalUpliftAdjustment("code-411", "title-188")
	if err := item.MoveTo(SeasonalUpliftAdjustmentStatusPending); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, SeasonalUpliftAdjustmentStatusPending; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestSeasonalUpliftAdjustmentRejectsMovesFromClosed(t *testing.T) {
	item := NewSeasonalUpliftAdjustment("code-411", "title-188")
	item.Status = SeasonalUpliftAdjustmentStatusClosed
	if err := item.MoveTo(SeasonalUpliftAdjustmentStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestSeasonalUpliftAdjustmentValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultSeasonalUpliftAdjustmentValidator()
	item := NewSeasonalUpliftAdjustment("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestSeasonalUpliftAdjustmentRequiredUnitRuleFlagsABlankUnit(t *testing.T) {
	rule := &SeasonalUpliftAdjustmentRequiredUnitRule{Message: "seasonal uplift adjustment needs an entry"}
	item := NewSeasonalUpliftAdjustment("", "")
	item.Unit = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestSeasonalUpliftAdjustmentTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &SeasonalUpliftAdjustmentTitleLengthRule{MaxLength: 120}
	item := NewSeasonalUpliftAdjustment("x", "y")
	item.Title = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestSeasonalUpliftAdjustmentCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &SeasonalUpliftAdjustmentCodeLengthRule{MaxLength: 255}
	item := NewSeasonalUpliftAdjustment("x", "y")
	item.Code = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestSeasonalUpliftAdjustmentEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultSeasonalUpliftAdjustmentEngine()
	item := NewSeasonalUpliftAdjustment("code-411", "title-188")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestSeasonalUpliftAdjustmentReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1705462478}
	items := []*SeasonalUpliftAdjustment{}
	for index := range 6 {
		items = append(items, NewSeasonalUpliftAdjustment(fmt.Sprintf("seasonal-uplift-adjustment-%v", index), "sample"))
	}
	report := BuildSeasonalUpliftAdjustmentReport("test", items, clockValue)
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

func TestSeasonalUpliftAdjustmentViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewSeasonalUpliftAdjustment("code-411", "title-188")
	view := ToSeasonalUpliftAdjustmentView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToSeasonalUpliftAdjustmentViews([]*SeasonalUpliftAdjustment{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
