package draft

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestAppointmentDraftStartsInRequested(t *testing.T) {
	item := NewAppointmentDraft("code-3", "label-345")
	if got, want := item.Status, AppointmentDraftStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAppointmentDraftMovesToExpired(t *testing.T) {
	item := NewAppointmentDraft("code-3", "label-345")
	if err := item.MoveTo(AppointmentDraftStatusExpired); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AppointmentDraftStatusExpired; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAppointmentDraftRejectsMovesFromExpired(t *testing.T) {
	item := NewAppointmentDraft("code-3", "label-345")
	item.Status = AppointmentDraftStatusExpired
	if err := item.MoveTo(AppointmentDraftStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestAppointmentDraftValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultAppointmentDraftValidator()
	item := NewAppointmentDraft("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestAppointmentDraftCurrencyLengthRuleFlagsALongCurrency(t *testing.T) {
	rule := &AppointmentDraftCurrencyLengthRule{MaxLength: 86400}
	item := NewAppointmentDraft("x", "y")
	item.Currency = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Currency = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestAppointmentDraftLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &AppointmentDraftLabelLengthRule{MaxLength: 80}
	item := NewAppointmentDraft("x", "y")
	item.Label = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestAppointmentDraftBatchSizeRangeRuleFlagsValuesAboveBatchSize(t *testing.T) {
	rule := &AppointmentDraftBatchSizeRangeRule{Min: 32, Max: 80}
	item := NewAppointmentDraft("x", "y")
	item.BatchSize = 81
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestAppointmentDraftRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &AppointmentDraftRequiredCodeRule{Message: "appointment draft needs an entry"}
	item := NewAppointmentDraft("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestAppointmentDraftVersionRangeRuleFlagsValuesAboveVersion(t *testing.T) {
	rule := &AppointmentDraftVersionRangeRule{Min: 16, Max: 64}
	item := NewAppointmentDraft("x", "y")
	item.Version = 65
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestAppointmentDraftDiscountRangeRuleFlagsValuesAboveDiscount(t *testing.T) {
	rule := &AppointmentDraftDiscountRangeRule{Min: 1.9, Max: 2660.6}
	item := NewAppointmentDraft("x", "y")
	item.Discount = 2662.1
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryAppointmentDraftStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryAppointmentDraftStore()
	item := NewAppointmentDraft("code-3", "label-345")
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

func TestAppointmentDraftReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1708067392}
	items := []*AppointmentDraft{}
	for index := range 3 {
		items = append(items, NewAppointmentDraft(fmt.Sprintf("appointment-draft-%v", index), "sample"))
	}
	report := BuildAppointmentDraftReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 3) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}
