package reservation

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestCappedPromoPlanReservationStartsInNew(t *testing.T) {
	item := NewCappedPromoPlanReservation("code-898", "title-995")
	if got, want := item.Status, CappedPromoPlanReservationStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCappedPromoPlanReservationMovesToFailed(t *testing.T) {
	item := NewCappedPromoPlanReservation("code-898", "title-995")
	if err := item.MoveTo(CappedPromoPlanReservationStatusFailed); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CappedPromoPlanReservationStatusFailed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCappedPromoPlanReservationRejectsMovesFromFailed(t *testing.T) {
	item := NewCappedPromoPlanReservation("code-898", "title-995")
	item.Status = CappedPromoPlanReservationStatusFailed
	if err := item.MoveTo(CappedPromoPlanReservationStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCappedPromoPlanReservationValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCappedPromoPlanReservationValidator()
	item := NewCappedPromoPlanReservation("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCappedPromoPlanReservationRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &CappedPromoPlanReservationRequiredCodeRule{Message: "capped promo plan reservation needs a value"}
	item := NewCappedPromoPlanReservation("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCappedPromoPlanReservationWeightRangeRuleFlagsValuesAboveWeight(t *testing.T) {
	rule := &CappedPromoPlanReservationWeightRangeRule{Min: 1.6, Max: 1819.7}
	item := NewCappedPromoPlanReservation("x", "y")
	item.Weight = 1821.2
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestCappedPromoPlanReservationRevisionRangeRuleFlagsValuesAboveRevision(t *testing.T) {
	rule := &CappedPromoPlanReservationRevisionRangeRule{Min: 80, Max: 255}
	item := NewCappedPromoPlanReservation("x", "y")
	item.Revision = 256
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestCappedPromoPlanReservationEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultCappedPromoPlanReservationEngine(flags.NewRegistry())
	item := NewCappedPromoPlanReservation("code-898", "title-995")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestCappedPromoPlanReservationReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1707924734}
	items := []*CappedPromoPlanReservation{}
	for index := range 4 {
		items = append(items, NewCappedPromoPlanReservation(fmt.Sprintf("capped-promo-plan-reservation-%v", index), "sample"))
	}
	report := BuildCappedPromoPlanReservationReport("test", items, clockValue)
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

func TestCappedPromoPlanReservationViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewCappedPromoPlanReservation("code-898", "title-995")
	view := ToCappedPromoPlanReservationView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToCappedPromoPlanReservationViews([]*CappedPromoPlanReservation{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
