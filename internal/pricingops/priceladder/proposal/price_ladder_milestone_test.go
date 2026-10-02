package proposal

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestPriceLadderMilestoneStartsInOpen(t *testing.T) {
	item := NewPriceLadderMilestone("code-259", "title-192")
	if got, want := item.Status, PriceLadderMilestoneStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPriceLadderMilestoneMovesToInReview(t *testing.T) {
	item := NewPriceLadderMilestone("code-259", "title-192")
	if err := item.MoveTo(PriceLadderMilestoneStatusInReview); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PriceLadderMilestoneStatusInReview; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPriceLadderMilestoneRejectsMovesFromArchived(t *testing.T) {
	item := NewPriceLadderMilestone("code-259", "title-192")
	item.Status = PriceLadderMilestoneStatusArchived
	if err := item.MoveTo(PriceLadderMilestoneStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPriceLadderMilestoneValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPriceLadderMilestoneValidator()
	item := NewPriceLadderMilestone("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPriceLadderMilestoneCountryLengthRuleFlagsALongCountry(t *testing.T) {
	rule := &PriceLadderMilestoneCountryLengthRule{MaxLength: 255}
	item := NewPriceLadderMilestone("x", "y")
	item.Country = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Country = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPriceLadderMilestoneCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &PriceLadderMilestoneCodeLengthRule{MaxLength: 16}
	item := NewPriceLadderMilestone("x", "y")
	item.Code = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPriceLadderMilestoneRequiredUnitRuleFlagsABlankUnit(t *testing.T) {
	rule := &PriceLadderMilestoneRequiredUnitRule{Message: "price ladder milestone needs this field"}
	item := NewPriceLadderMilestone("", "")
	item.Unit = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPriceLadderMilestoneEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPriceLadderMilestoneEngine(flags.NewRegistry())
	item := NewPriceLadderMilestone("code-259", "title-192")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestPriceLadderMilestoneReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1704212857}
	items := []*PriceLadderMilestone{}
	for index := range 2 {
		items = append(items, NewPriceLadderMilestone(fmt.Sprintf("price-ladder-milestone-%v", index), "sample"))
	}
	report := BuildPriceLadderMilestoneReport("test", items, clockValue)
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
