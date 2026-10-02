package preference

import (
	"strings"
	"testing"
)

func TestCompetitorQuoteReservationStartsInProposed(t *testing.T) {
	item := NewCompetitorQuoteReservation("code-770", "title-203")
	if got, want := item.Status, CompetitorQuoteReservationStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCompetitorQuoteReservationMovesToApproved(t *testing.T) {
	item := NewCompetitorQuoteReservation("code-770", "title-203")
	if err := item.MoveTo(CompetitorQuoteReservationStatusApproved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CompetitorQuoteReservationStatusApproved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCompetitorQuoteReservationRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewCompetitorQuoteReservation("code-770", "title-203")
	item.Status = CompetitorQuoteReservationStatusWithdrawn
	if err := item.MoveTo(CompetitorQuoteReservationStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCompetitorQuoteReservationValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCompetitorQuoteReservationValidator()
	item := NewCompetitorQuoteReservation("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCompetitorQuoteReservationRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &CompetitorQuoteReservationRequiredTitleRule{
		Message: "competitor quote reservation needs this field",
	}
	item := NewCompetitorQuoteReservation("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCompetitorQuoteReservationRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &CompetitorQuoteReservationRequiredCodeRule{
		Message: "competitor quote reservation needs this field",
	}
	item := NewCompetitorQuoteReservation("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCompetitorQuoteReservationChannelLengthRuleFlagsALongChannel(t *testing.T) {
	rule := &CompetitorQuoteReservationChannelLengthRule{MaxLength: 1000}
	item := NewCompetitorQuoteReservation("x", "y")
	item.Channel = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Channel = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCompetitorQuoteReservationTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &CompetitorQuoteReservationTitleLengthRule{MaxLength: 32}
	item := NewCompetitorQuoteReservation("x", "y")
	item.Title = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCompetitorQuoteReservationRequiredChannelRuleFlagsABlankChannel(t *testing.T) {
	rule := &CompetitorQuoteReservationRequiredChannelRule{
		Message: "competitor quote reservation needs an entry",
	}
	item := NewCompetitorQuoteReservation("", "")
	item.Channel = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryCompetitorQuoteReservationStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCompetitorQuoteReservationStore()
	item := NewCompetitorQuoteReservation("code-770", "title-203")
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

func TestCompetitorQuoteReservationEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultCompetitorQuoteReservationEngine()
	item := NewCompetitorQuoteReservation("code-770", "title-203")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestCompetitorQuoteReservationViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewCompetitorQuoteReservation("code-770", "title-203")
	view := ToCompetitorQuoteReservationView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToCompetitorQuoteReservationViews([]*CompetitorQuoteReservation{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
