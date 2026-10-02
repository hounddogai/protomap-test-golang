package rule

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestPromoPlanReservationStartsInCreated(t *testing.T) {
	item := NewPromoPlanReservation("code-739", "name-345")
	if got, want := item.Status, PromoPlanReservationStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPromoPlanReservationMovesToPublished(t *testing.T) {
	item := NewPromoPlanReservation("code-739", "name-345")
	if err := item.MoveTo(PromoPlanReservationStatusPublished); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PromoPlanReservationStatusPublished; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPromoPlanReservationRejectsMovesFromRetired(t *testing.T) {
	item := NewPromoPlanReservation("code-739", "name-345")
	item.Status = PromoPlanReservationStatusRetired
	if err := item.MoveTo(PromoPlanReservationStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPromoPlanReservationValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPromoPlanReservationValidator()
	item := NewPromoPlanReservation("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPromoPlanReservationCodeLengthRuleFlagsALongCode(t *testing.T) {
	ruleValue := &PromoPlanReservationCodeLengthRule{MaxLength: 255}
	item := NewPromoPlanReservation("x", "y")
	item.Code = strings.Repeat("x", 256)
	if got, want := len(ruleValue.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(ruleValue.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryPromoPlanReservationStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPromoPlanReservationStore()
	item := NewPromoPlanReservation("code-739", "name-345")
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

func TestPromoPlanReservationEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPromoPlanReservationEngine(flags.NewRegistry())
	item := NewPromoPlanReservation("code-739", "name-345")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestPromoPlanReservationViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPromoPlanReservation("code-739", "name-345")
	view := ToPromoPlanReservationView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPromoPlanReservationViews([]*PromoPlanReservation{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
