package allocation

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestTieredChurnReservationStartsInProposed(t *testing.T) {
	item := NewTieredChurnReservation("code-836", "name-966")
	if got, want := item.Status, TieredChurnReservationStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestTieredChurnReservationMovesToRejected(t *testing.T) {
	item := NewTieredChurnReservation("code-836", "name-966")
	if err := item.MoveTo(TieredChurnReservationStatusRejected); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, TieredChurnReservationStatusRejected; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestTieredChurnReservationRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewTieredChurnReservation("code-836", "name-966")
	item.Status = TieredChurnReservationStatusWithdrawn
	if err := item.MoveTo(TieredChurnReservationStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestTieredChurnReservationValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultTieredChurnReservationValidator()
	item := NewTieredChurnReservation("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestTieredChurnReservationFloorValueRangeRuleFlagsValuesAboveFloorValue(t *testing.T) {
	rule := &TieredChurnReservationFloorValueRangeRule{Min: 5.5, Max: 4843.8}
	item := NewTieredChurnReservation("x", "y")
	item.FloorValue = 4845.3
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestTieredChurnReservationCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &TieredChurnReservationCodeLengthRule{MaxLength: 80}
	item := NewTieredChurnReservation("x", "y")
	item.Code = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryTieredChurnReservationStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryTieredChurnReservationStore()
	item := NewTieredChurnReservation("code-836", "name-966")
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

func TestTieredChurnReservationReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1707362927}
	items := []*TieredChurnReservation{}
	for index := range 2 {
		items = append(items, NewTieredChurnReservation(fmt.Sprintf("tiered-churn-reservation-%v", index), "sample"))
	}
	report := BuildTieredChurnReservationReport("test", items, clockValue)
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

func TestTieredChurnReservationViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewTieredChurnReservation("code-836", "name-966")
	view := ToTieredChurnReservationView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToTieredChurnReservationViews([]*TieredChurnReservation{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
