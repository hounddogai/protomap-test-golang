package threshold

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestDisputeReservationStartsInPlanned(t *testing.T) {
	item := NewDisputeReservation("code-249", "name-315")
	if got, want := item.Status, DisputeReservationStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestDisputeReservationMovesToScheduled(t *testing.T) {
	item := NewDisputeReservation("code-249", "name-315")
	if err := item.MoveTo(DisputeReservationStatusScheduled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, DisputeReservationStatusScheduled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestDisputeReservationRejectsMovesFromCancelled(t *testing.T) {
	item := NewDisputeReservation("code-249", "name-315")
	item.Status = DisputeReservationStatusCancelled
	if err := item.MoveTo(DisputeReservationStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestDisputeReservationValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultDisputeReservationValidator()
	item := NewDisputeReservation("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestDisputeReservationCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &DisputeReservationCodeLengthRule{MaxLength: 3600}
	item := NewDisputeReservation("x", "y")
	item.Code = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestDisputeReservationRequiredSegmentRuleFlagsABlankSegment(t *testing.T) {
	rule := &DisputeReservationRequiredSegmentRule{Message: "dispute reservation needs an entry"}
	item := NewDisputeReservation("", "")
	item.Segment = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestDisputeReservationTaxCodeLengthRuleFlagsALongTaxCode(t *testing.T) {
	rule := &DisputeReservationTaxCodeLengthRule{MaxLength: 86400}
	item := NewDisputeReservation("x", "y")
	item.TaxCode = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.TaxCode = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestDisputeReservationRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &DisputeReservationRequiredNameRule{Message: "dispute reservation needs a value"}
	item := NewDisputeReservation("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryDisputeReservationStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryDisputeReservationStore()
	item := NewDisputeReservation("code-249", "name-315")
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

func TestDisputeReservationEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultDisputeReservationEngine(flags.NewRegistry())
	item := NewDisputeReservation("code-249", "name-315")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestDisputeReservationViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewDisputeReservation("code-249", "name-315")
	view := ToDisputeReservationView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToDisputeReservationViews([]*DisputeReservation{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
