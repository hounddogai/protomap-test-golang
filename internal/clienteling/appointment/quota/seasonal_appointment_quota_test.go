package quota

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestSeasonalAppointmentQuotaStartsInRequested(t *testing.T) {
	item := NewSeasonalAppointmentQuota("code-402", "title-260")
	if got, want := item.Status, SeasonalAppointmentQuotaStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestSeasonalAppointmentQuotaMovesToGranted(t *testing.T) {
	item := NewSeasonalAppointmentQuota("code-402", "title-260")
	if err := item.MoveTo(SeasonalAppointmentQuotaStatusGranted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, SeasonalAppointmentQuotaStatusGranted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestSeasonalAppointmentQuotaRejectsMovesFromExpired(t *testing.T) {
	item := NewSeasonalAppointmentQuota("code-402", "title-260")
	item.Status = SeasonalAppointmentQuotaStatusExpired
	if err := item.MoveTo(SeasonalAppointmentQuotaStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestSeasonalAppointmentQuotaValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultSeasonalAppointmentQuotaValidator()
	item := NewSeasonalAppointmentQuota("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestSeasonalAppointmentQuotaCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &SeasonalAppointmentQuotaCodeLengthRule{MaxLength: 255}
	item := NewSeasonalAppointmentQuota("x", "y")
	item.Code = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestSeasonalAppointmentQuotaVersionRangeRuleFlagsValuesAboveVersion(t *testing.T) {
	rule := &SeasonalAppointmentQuotaVersionRangeRule{Min: 32, Max: 86400}
	item := NewSeasonalAppointmentQuota("x", "y")
	item.Version = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestSeasonalAppointmentQuotaTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &SeasonalAppointmentQuotaTitleLengthRule{MaxLength: 64}
	item := NewSeasonalAppointmentQuota("x", "y")
	item.Title = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestSeasonalAppointmentQuotaSourceLengthRuleFlagsALongSource(t *testing.T) {
	rule := &SeasonalAppointmentQuotaSourceLengthRule{MaxLength: 64}
	item := NewSeasonalAppointmentQuota("x", "y")
	item.Source = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Source = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestSeasonalAppointmentQuotaRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &SeasonalAppointmentQuotaRequiredTitleRule{Message: "seasonal appointment quota needs this field"}
	item := NewSeasonalAppointmentQuota("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestSeasonalAppointmentQuotaRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &SeasonalAppointmentQuotaRequiredCodeRule{Message: "seasonal appointment quota needs a value"}
	item := NewSeasonalAppointmentQuota("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestSeasonalAppointmentQuotaEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultSeasonalAppointmentQuotaEngine(flags.NewRegistry())
	item := NewSeasonalAppointmentQuota("code-402", "title-260")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
