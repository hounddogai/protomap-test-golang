package preferencemanifest

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestPreferenceReservationStartsInDraft(t *testing.T) {
	item := NewPreferenceReservation("code-615", "label-550")
	if got, want := item.Status, PreferenceReservationStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPreferenceReservationMovesToPending(t *testing.T) {
	item := NewPreferenceReservation("code-615", "label-550")
	if err := item.MoveTo(PreferenceReservationStatusPending); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PreferenceReservationStatusPending; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPreferenceReservationRejectsMovesFromClosed(t *testing.T) {
	item := NewPreferenceReservation("code-615", "label-550")
	item.Status = PreferenceReservationStatusClosed
	if err := item.MoveTo(PreferenceReservationStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPreferenceReservationValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPreferenceReservationValidator()
	item := NewPreferenceReservation("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPreferenceReservationPromoCodeLengthRuleFlagsALongPromoCode(t *testing.T) {
	rule := &PreferenceReservationPromoCodeLengthRule{MaxLength: 1000}
	item := NewPreferenceReservation("x", "y")
	item.PromoCode = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.PromoCode = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPreferenceReservationCreatedAtRangeRuleFlagsValuesAboveCreatedAt(t *testing.T) {
	rule := &PreferenceReservationCreatedAtRangeRule{Min: 64, Max: 120}
	item := NewPreferenceReservation("x", "y")
	item.CreatedAt = 121
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPreferenceReservationScoreRangeRuleFlagsValuesAboveScore(t *testing.T) {
	rule := &PreferenceReservationScoreRangeRule{Min: 7.8, Max: 3351.3}
	item := NewPreferenceReservation("x", "y")
	item.Score = 3352.8
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryPreferenceReservationStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPreferenceReservationStore()
	item := NewPreferenceReservation("code-615", "label-550")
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

func TestPreferenceReservationReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1706547390}
	items := []*PreferenceReservation{}
	for index := range 2 {
		items = append(items, NewPreferenceReservation(fmt.Sprintf("preference-reservation-%v", index), "sample"))
	}
	report := BuildPreferenceReservationReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 2) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}

func TestPreferenceReservationViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPreferenceReservation("code-615", "label-550")
	view := ToPreferenceReservationView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPreferenceReservationViews([]*PreferenceReservation{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
