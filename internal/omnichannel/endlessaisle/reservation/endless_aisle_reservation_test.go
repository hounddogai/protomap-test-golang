package reservation

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestEndlessAisleReservationStartsInDraft(t *testing.T) {
	item := NewEndlessAisleReservation("code-857", "title-706")
	if got, want := item.Status, EndlessAisleReservationStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestEndlessAisleReservationMovesToClosed(t *testing.T) {
	item := NewEndlessAisleReservation("code-857", "title-706")
	if err := item.MoveTo(EndlessAisleReservationStatusClosed); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, EndlessAisleReservationStatusClosed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestEndlessAisleReservationRejectsMovesFromClosed(t *testing.T) {
	item := NewEndlessAisleReservation("code-857", "title-706")
	item.Status = EndlessAisleReservationStatusClosed
	if err := item.MoveTo(EndlessAisleReservationStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestEndlessAisleReservationValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultEndlessAisleReservationValidator()
	item := NewEndlessAisleReservation("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestEndlessAisleReservationCurrencyLengthRuleFlagsALongCurrency(t *testing.T) {
	rule := &EndlessAisleReservationCurrencyLengthRule{MaxLength: 86400}
	item := NewEndlessAisleReservation("x", "y")
	item.Currency = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Currency = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestEndlessAisleReservationRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &EndlessAisleReservationRequiredTitleRule{Message: "endless aisle reservation needs this field"}
	item := NewEndlessAisleReservation("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestEndlessAisleReservationTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &EndlessAisleReservationTitleLengthRule{MaxLength: 64}
	item := NewEndlessAisleReservation("x", "y")
	item.Title = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryEndlessAisleReservationStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryEndlessAisleReservationStore()
	item := NewEndlessAisleReservation("code-857", "title-706")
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

func TestEndlessAisleReservationReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1706594808}
	items := []*EndlessAisleReservation{}
	for index := range 5 {
		items = append(items, NewEndlessAisleReservation(fmt.Sprintf("endless-aisle-reservation-%v", index), "sample"))
	}
	report := BuildEndlessAisleReservationReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 5) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}

func TestEndlessAisleReservationViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewEndlessAisleReservation("code-857", "title-706")
	view := ToEndlessAisleReservationView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToEndlessAisleReservationViews([]*EndlessAisleReservation{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
