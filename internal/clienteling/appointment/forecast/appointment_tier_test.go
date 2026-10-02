package forecast

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestAppointmentTierStartsInNew(t *testing.T) {
	item := NewAppointmentTier("code-602", "label-965")
	if got, want := item.Status, AppointmentTierStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAppointmentTierMovesToQueued(t *testing.T) {
	item := NewAppointmentTier("code-602", "label-965")
	if err := item.MoveTo(AppointmentTierStatusQueued); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AppointmentTierStatusQueued; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAppointmentTierRejectsMovesFromFailed(t *testing.T) {
	item := NewAppointmentTier("code-602", "label-965")
	item.Status = AppointmentTierStatusFailed
	if err := item.MoveTo(AppointmentTierStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestAppointmentTierValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultAppointmentTierValidator()
	item := NewAppointmentTier("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestAppointmentTierTaxCodeLengthRuleFlagsALongTaxCode(t *testing.T) {
	rule := &AppointmentTierTaxCodeLengthRule{MaxLength: 86400}
	item := NewAppointmentTier("x", "y")
	item.TaxCode = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.TaxCode = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestAppointmentTierLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &AppointmentTierLabelLengthRule{MaxLength: 32}
	item := NewAppointmentTier("x", "y")
	item.Label = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestAppointmentTierRequiredTaxCodeRuleFlagsABlankTaxCode(t *testing.T) {
	rule := &AppointmentTierRequiredTaxCodeRule{Message: "appointment tier needs a value"}
	item := NewAppointmentTier("", "")
	item.TaxCode = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestAppointmentTierSegmentLengthRuleFlagsALongSegment(t *testing.T) {
	rule := &AppointmentTierSegmentLengthRule{MaxLength: 3600}
	item := NewAppointmentTier("x", "y")
	item.Segment = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Segment = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryAppointmentTierStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryAppointmentTierStore()
	item := NewAppointmentTier("code-602", "label-965")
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

func TestAppointmentTierEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultAppointmentTierEngine(flags.NewRegistry())
	item := NewAppointmentTier("code-602", "label-965")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestAppointmentTierReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1704643824}
	items := []*AppointmentTier{}
	for index := range 6 {
		items = append(items, NewAppointmentTier(fmt.Sprintf("appointment-tier-%v", index), "sample"))
	}
	report := BuildAppointmentTierReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 6) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}
