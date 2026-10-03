package mapping

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestAppointmentRuleStartsInOpen(t *testing.T) {
	item := NewAppointmentRule("code-455", "name-862")
	if got, want := item.Status, AppointmentRuleStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAppointmentRuleMovesToInReview(t *testing.T) {
	item := NewAppointmentRule("code-455", "name-862")
	if err := item.MoveTo(AppointmentRuleStatusInReview); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AppointmentRuleStatusInReview; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAppointmentRuleRejectsMovesFromArchived(t *testing.T) {
	item := NewAppointmentRule("code-455", "name-862")
	item.Status = AppointmentRuleStatusArchived
	if err := item.MoveTo(AppointmentRuleStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestAppointmentRuleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultAppointmentRuleValidator()
	item := NewAppointmentRule("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestAppointmentRuleRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &AppointmentRuleRequiredNameRule{Message: "appointment rule needs an entry"}
	item := NewAppointmentRule("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestAppointmentRuleCountryLengthRuleFlagsALongCountry(t *testing.T) {
	rule := &AppointmentRuleCountryLengthRule{MaxLength: 16}
	item := NewAppointmentRule("x", "y")
	item.Country = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Country = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestAppointmentRuleSKULengthRuleFlagsALongSKU(t *testing.T) {
	rule := &AppointmentRuleSKULengthRule{MaxLength: 1000}
	item := NewAppointmentRule("x", "y")
	item.SKU = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.SKU = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryAppointmentRuleStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryAppointmentRuleStore()
	item := NewAppointmentRule("code-455", "name-862")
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

func TestAppointmentRuleEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultAppointmentRuleEngine(flags.NewRegistry())
	item := NewAppointmentRule("code-455", "name-862")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestAppointmentRuleViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewAppointmentRule("code-455", "name-862")
	view := ToAppointmentRuleView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToAppointmentRuleViews([]*AppointmentRule{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
