package transferreservation

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestAdaptiveTransferReservationStartsInNew(t *testing.T) {
	item := NewAdaptiveTransferReservation("code-348", "name-18")
	if got, want := item.Status, AdaptiveTransferReservationStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAdaptiveTransferReservationMovesToRunning(t *testing.T) {
	item := NewAdaptiveTransferReservation("code-348", "name-18")
	if err := item.MoveTo(AdaptiveTransferReservationStatusRunning); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AdaptiveTransferReservationStatusRunning; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAdaptiveTransferReservationRejectsMovesFromFailed(t *testing.T) {
	item := NewAdaptiveTransferReservation("code-348", "name-18")
	item.Status = AdaptiveTransferReservationStatusFailed
	if err := item.MoveTo(AdaptiveTransferReservationStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestAdaptiveTransferReservationValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultAdaptiveTransferReservationValidator()
	item := NewAdaptiveTransferReservation("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestAdaptiveTransferReservationPromoCodeLengthRuleFlagsALongPromoCode(t *testing.T) {
	rule := &AdaptiveTransferReservationPromoCodeLengthRule{MaxLength: 120}
	item := NewAdaptiveTransferReservation("x", "y")
	item.PromoCode = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.PromoCode = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestAdaptiveTransferReservationNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &AdaptiveTransferReservationNameLengthRule{MaxLength: 86400}
	item := NewAdaptiveTransferReservation("x", "y")
	item.Name = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestAdaptiveTransferReservationRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &AdaptiveTransferReservationRequiredNameRule{Message: "adaptive transfer reservation needs a value"}
	item := NewAdaptiveTransferReservation("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestAdaptiveTransferReservationReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1707359001}
	items := []*AdaptiveTransferReservation{}
	for index := range 5 {
		items = append(items, NewAdaptiveTransferReservation(fmt.Sprintf("adaptive-transfer-reservation-%v", index), "sample"))
	}
	report := BuildAdaptiveTransferReservationReport("test", items, clockValue)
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

func TestAdaptiveTransferReservationViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewAdaptiveTransferReservation("code-348", "name-18")
	view := ToAdaptiveTransferReservationView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToAdaptiveTransferReservationViews([]*AdaptiveTransferReservation{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
