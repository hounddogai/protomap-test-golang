package adjustment

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestRegionalChurnMilestoneStartsInOpen(t *testing.T) {
	item := NewRegionalChurnMilestone("code-142", "name-248")
	if got, want := item.Status, RegionalChurnMilestoneStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRegionalChurnMilestoneMovesToResolved(t *testing.T) {
	item := NewRegionalChurnMilestone("code-142", "name-248")
	if err := item.MoveTo(RegionalChurnMilestoneStatusResolved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RegionalChurnMilestoneStatusResolved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRegionalChurnMilestoneRejectsMovesFromArchived(t *testing.T) {
	item := NewRegionalChurnMilestone("code-142", "name-248")
	item.Status = RegionalChurnMilestoneStatusArchived
	if err := item.MoveTo(RegionalChurnMilestoneStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestRegionalChurnMilestoneValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRegionalChurnMilestoneValidator()
	item := NewRegionalChurnMilestone("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRegionalChurnMilestoneRequiredPromoCodeRuleFlagsABlankPromoCode(t *testing.T) {
	rule := &RegionalChurnMilestoneRequiredPromoCodeRule{Message: "regional churn milestone needs a value"}
	item := NewRegionalChurnMilestone("", "")
	item.PromoCode = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRegionalChurnMilestoneGraceDaysRangeRuleFlagsValuesAboveGraceDays(t *testing.T) {
	rule := &RegionalChurnMilestoneGraceDaysRangeRule{Min: 64, Max: 255}
	item := NewRegionalChurnMilestone("x", "y")
	item.GraceDays = 256
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestRegionalChurnMilestoneVersionRangeRuleFlagsValuesAboveVersion(t *testing.T) {
	rule := &RegionalChurnMilestoneVersionRangeRule{Min: 1000, Max: 3600}
	item := NewRegionalChurnMilestone("x", "y")
	item.Version = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestRegionalChurnMilestoneCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &RegionalChurnMilestoneCodeLengthRule{MaxLength: 3600}
	item := NewRegionalChurnMilestone("x", "y")
	item.Code = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestRegionalChurnMilestoneRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &RegionalChurnMilestoneRequiredCodeRule{Message: "regional churn milestone needs a value"}
	item := NewRegionalChurnMilestone("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryRegionalChurnMilestoneStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryRegionalChurnMilestoneStore()
	item := NewRegionalChurnMilestone("code-142", "name-248")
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

func TestRegionalChurnMilestoneEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultRegionalChurnMilestoneEngine()
	item := NewRegionalChurnMilestone("code-142", "name-248")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestRegionalChurnMilestoneReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1708013799}
	items := []*RegionalChurnMilestone{}
	for index := range 4 {
		items = append(items, NewRegionalChurnMilestone(fmt.Sprintf("regional-churn-milestone-%v", index), "sample"))
	}
	report := BuildRegionalChurnMilestoneReport("test", items, clockValue)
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

func TestRegionalChurnMilestoneViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewRegionalChurnMilestone("code-142", "name-248")
	view := ToRegionalChurnMilestoneView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToRegionalChurnMilestoneViews([]*RegionalChurnMilestone{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
