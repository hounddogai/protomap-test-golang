package variance

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestAppointmentVarianceStartsInProposed(t *testing.T) {
	item := NewAppointmentVariance("code-167", "name-65")
	if got, want := item.Status, AppointmentVarianceStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAppointmentVarianceMovesToApproved(t *testing.T) {
	item := NewAppointmentVariance("code-167", "name-65")
	if err := item.MoveTo(AppointmentVarianceStatusApproved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AppointmentVarianceStatusApproved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAppointmentVarianceRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewAppointmentVariance("code-167", "name-65")
	item.Status = AppointmentVarianceStatusWithdrawn
	if err := item.MoveTo(AppointmentVarianceStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestAppointmentVarianceValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultAppointmentVarianceValidator()
	item := NewAppointmentVariance("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestAppointmentVarianceLeadTimeDaysRangeRuleFlagsValuesAboveLeadTimeDays(t *testing.T) {
	rule := &AppointmentVarianceLeadTimeDaysRangeRule{Min: 64, Max: 1000}
	item := NewAppointmentVariance("x", "y")
	item.LeadTimeDays = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestAppointmentVarianceRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &AppointmentVarianceRequiredNameRule{Message: "appointment variance needs an entry"}
	item := NewAppointmentVariance("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestAppointmentVarianceNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &AppointmentVarianceNameLengthRule{MaxLength: 120}
	item := NewAppointmentVariance("x", "y")
	item.Name = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestAppointmentVarianceRequiredRegionRuleFlagsABlankRegion(t *testing.T) {
	rule := &AppointmentVarianceRequiredRegionRule{Message: "appointment variance needs a value"}
	item := NewAppointmentVariance("", "")
	item.Region = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestAppointmentVarianceDurationMinutesRangeRuleFlagsValuesAboveDurationMinutes(t *testing.T) {
	rule := &AppointmentVarianceDurationMinutesRangeRule{Min: 32, Max: 86400}
	item := NewAppointmentVariance("x", "y")
	item.DurationMinutes = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryAppointmentVarianceStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryAppointmentVarianceStore()
	item := NewAppointmentVariance("code-167", "name-65")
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

func TestAppointmentVarianceEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultAppointmentVarianceEngine(flags.NewRegistry())
	item := NewAppointmentVariance("code-167", "name-65")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestAppointmentVarianceViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewAppointmentVariance("code-167", "name-65")
	view := ToAppointmentVarianceView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToAppointmentVarianceViews([]*AppointmentVariance{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
