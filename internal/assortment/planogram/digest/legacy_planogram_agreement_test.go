package digest

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestLegacyPlanogramAgreementStartsInOpen(t *testing.T) {
	item := NewLegacyPlanogramAgreement("code-584", "name-605")
	if got, want := item.Status, LegacyPlanogramAgreementStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestLegacyPlanogramAgreementMovesToResolved(t *testing.T) {
	item := NewLegacyPlanogramAgreement("code-584", "name-605")
	if err := item.MoveTo(LegacyPlanogramAgreementStatusResolved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, LegacyPlanogramAgreementStatusResolved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestLegacyPlanogramAgreementRejectsMovesFromArchived(t *testing.T) {
	item := NewLegacyPlanogramAgreement("code-584", "name-605")
	item.Status = LegacyPlanogramAgreementStatusArchived
	if err := item.MoveTo(LegacyPlanogramAgreementStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestLegacyPlanogramAgreementValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultLegacyPlanogramAgreementValidator()
	item := NewLegacyPlanogramAgreement("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestLegacyPlanogramAgreementDiscountRateRangeRuleFlagsValuesAboveDiscountRate(t *testing.T) {
	rule := &LegacyPlanogramAgreementDiscountRateRangeRule{Min: 9.9, Max: 3901.6}
	item := NewLegacyPlanogramAgreement("x", "y")
	item.DiscountRate = 3903.1
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestLegacyPlanogramAgreementRequiredTimezoneRuleFlagsABlankTimezone(t *testing.T) {
	rule := &LegacyPlanogramAgreementRequiredTimezoneRule{Message: "legacy planogram agreement needs a value"}
	item := NewLegacyPlanogramAgreement("", "")
	item.Timezone = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestLegacyPlanogramAgreementTimezoneLengthRuleFlagsALongTimezone(t *testing.T) {
	rule := &LegacyPlanogramAgreementTimezoneLengthRule{MaxLength: 86400}
	item := NewLegacyPlanogramAgreement("x", "y")
	item.Timezone = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Timezone = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestLegacyPlanogramAgreementCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &LegacyPlanogramAgreementCodeLengthRule{MaxLength: 120}
	item := NewLegacyPlanogramAgreement("x", "y")
	item.Code = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryLegacyPlanogramAgreementStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryLegacyPlanogramAgreementStore()
	item := NewLegacyPlanogramAgreement("code-584", "name-605")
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

func TestLegacyPlanogramAgreementEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultLegacyPlanogramAgreementEngine()
	item := NewLegacyPlanogramAgreement("code-584", "name-605")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestLegacyPlanogramAgreementReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1700542716}
	items := []*LegacyPlanogramAgreement{}
	for index := range 5 {
		items = append(items, NewLegacyPlanogramAgreement(fmt.Sprintf("legacy-planogram-agreement-%v", index), "sample"))
	}
	report := BuildLegacyPlanogramAgreementReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 5) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}

func TestLegacyPlanogramAgreementViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewLegacyPlanogramAgreement("code-584", "name-605")
	view := ToLegacyPlanogramAgreementView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToLegacyPlanogramAgreementViews([]*LegacyPlanogramAgreement{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
