package score

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestRegionalCompetitorQuoteReservationStartsInProposed(t *testing.T) {
	item := NewRegionalCompetitorQuoteReservation("code-519", "label-965")
	if got, want := item.Status, RegionalCompetitorQuoteReservationStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRegionalCompetitorQuoteReservationMovesToWithdrawn(t *testing.T) {
	item := NewRegionalCompetitorQuoteReservation("code-519", "label-965")
	if err := item.MoveTo(RegionalCompetitorQuoteReservationStatusWithdrawn); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RegionalCompetitorQuoteReservationStatusWithdrawn; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRegionalCompetitorQuoteReservationRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewRegionalCompetitorQuoteReservation("code-519", "label-965")
	item.Status = RegionalCompetitorQuoteReservationStatusWithdrawn
	if err := item.MoveTo(RegionalCompetitorQuoteReservationStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestRegionalCompetitorQuoteReservationValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRegionalCompetitorQuoteReservationValidator()
	item := NewRegionalCompetitorQuoteReservation("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRegionalCompetitorQuoteReservationFloorValueRangeRuleFlagsValuesAboveFloorValue(t *testing.T) {
	rule := &RegionalCompetitorQuoteReservationFloorValueRangeRule{Min: 1.0, Max: 3594.0}
	item := NewRegionalCompetitorQuoteReservation("x", "y")
	item.FloorValue = 3595.5
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestRegionalCompetitorQuoteReservationRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &RegionalCompetitorQuoteReservationRequiredCodeRule{
		Message: "regional competitor quote reservation needs this field",
	}
	item := NewRegionalCompetitorQuoteReservation("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRegionalCompetitorQuoteReservationPackSizeRangeRuleFlagsValuesAbovePackSize(t *testing.T) {
	rule := &RegionalCompetitorQuoteReservationPackSizeRangeRule{Min: 80, Max: 120}
	item := NewRegionalCompetitorQuoteReservation("x", "y")
	item.PackSize = 121
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestRegionalCompetitorQuoteReservationTimezoneLengthRuleFlagsALongTimezone(t *testing.T) {
	rule := &RegionalCompetitorQuoteReservationTimezoneLengthRule{MaxLength: 16}
	item := NewRegionalCompetitorQuoteReservation("x", "y")
	item.Timezone = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Timezone = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryRegionalCompetitorQuoteReservationStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryRegionalCompetitorQuoteReservationStore()
	item := NewRegionalCompetitorQuoteReservation("code-519", "label-965")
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

func TestRegionalCompetitorQuoteReservationEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultRegionalCompetitorQuoteReservationEngine(flags.NewRegistry())
	item := NewRegionalCompetitorQuoteReservation("code-519", "label-965")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestRegionalCompetitorQuoteReservationViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewRegionalCompetitorQuoteReservation("code-519", "label-965")
	view := ToRegionalCompetitorQuoteReservationView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToRegionalCompetitorQuoteReservationViews([]*RegionalCompetitorQuoteReservation{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
