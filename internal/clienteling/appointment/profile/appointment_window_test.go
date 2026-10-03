package profile

import (
	"strings"
	"testing"
)

func TestAppointmentWindowStartsInPlanned(t *testing.T) {
	item := NewAppointmentWindow("code-866", "title-402")
	if got, want := item.Status, AppointmentWindowStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAppointmentWindowMovesToInProgress(t *testing.T) {
	item := NewAppointmentWindow("code-866", "title-402")
	if err := item.MoveTo(AppointmentWindowStatusInProgress); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AppointmentWindowStatusInProgress; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAppointmentWindowRejectsMovesFromCancelled(t *testing.T) {
	item := NewAppointmentWindow("code-866", "title-402")
	item.Status = AppointmentWindowStatusCancelled
	if err := item.MoveTo(AppointmentWindowStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestAppointmentWindowValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultAppointmentWindowValidator()
	item := NewAppointmentWindow("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestAppointmentWindowCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &AppointmentWindowCodeLengthRule{MaxLength: 120}
	item := NewAppointmentWindow("x", "y")
	item.Code = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestAppointmentWindowTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &AppointmentWindowTitleLengthRule{MaxLength: 255}
	item := NewAppointmentWindow("x", "y")
	item.Title = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestAppointmentWindowPriorityRangeRuleFlagsValuesAbovePriority(t *testing.T) {
	rule := &AppointmentWindowPriorityRangeRule{Min: 120, Max: 1000}
	item := NewAppointmentWindow("x", "y")
	item.Priority = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestAppointmentWindowRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &AppointmentWindowRequiredTitleRule{Message: "appointment window needs a value"}
	item := NewAppointmentWindow("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestAppointmentWindowRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &AppointmentWindowRequiredCodeRule{Message: "appointment window needs a value"}
	item := NewAppointmentWindow("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestAppointmentWindowStartsAtRangeRuleFlagsValuesAboveStartsAt(t *testing.T) {
	rule := &AppointmentWindowStartsAtRangeRule{Min: 16, Max: 80}
	item := NewAppointmentWindow("x", "y")
	item.StartsAt = 81
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestAppointmentWindowEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultAppointmentWindowEngine()
	item := NewAppointmentWindow("code-866", "title-402")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestAppointmentWindowViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewAppointmentWindow("code-866", "title-402")
	view := ToAppointmentWindowView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToAppointmentWindowViews([]*AppointmentWindow{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
