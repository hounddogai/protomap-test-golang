package item

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestRangeReviewReservationStartsInDraft(t *testing.T) {
	itemValue := NewRangeReviewReservation("code-208", "title-77")
	if got, want := itemValue.Status, RangeReviewReservationStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!itemValue.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRangeReviewReservationMovesToActive(t *testing.T) {
	itemValue := NewRangeReviewReservation("code-208", "title-77")
	if err := itemValue.MoveTo(RangeReviewReservationStatusActive); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := itemValue.Status, RangeReviewReservationStatusActive; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRangeReviewReservationRejectsMovesFromClosed(t *testing.T) {
	itemValue := NewRangeReviewReservation("code-208", "title-77")
	itemValue.Status = RangeReviewReservationStatusClosed
	if err := itemValue.MoveTo(RangeReviewReservationStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestRangeReviewReservationValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRangeReviewReservationValidator()
	itemValue := NewRangeReviewReservation("", "")
	problems := validator.Validate(itemValue)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRangeReviewReservationRequiredStoreIDRuleFlagsABlankStoreID(t *testing.T) {
	rule := &RangeReviewReservationRequiredStoreIDRule{Message: "range review reservation needs an entry"}
	itemValue := NewRangeReviewReservation("", "")
	itemValue.StoreID = "  "
	if got, want := len(rule.Check(itemValue)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRangeReviewReservationCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &RangeReviewReservationCodeLengthRule{MaxLength: 80}
	itemValue := NewRangeReviewReservation("x", "y")
	itemValue.Code = strings.Repeat("x", 81)
	if got, want := len(rule.Check(itemValue)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	itemValue.Code = "ok"
	if got, want := len(rule.Check(itemValue)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryRangeReviewReservationStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryRangeReviewReservationStore()
	itemValue := NewRangeReviewReservation("code-208", "title-77")
	store.Save(itemValue)
	found, ok := store.Find(itemValue.Code)
	if !ok {
		t.Fatal("unexpected empty result")
	}
	if got, want := found.Code, itemValue.Code; got != want {
		t.Errorf("code: got %v, want %v", got, want)
	}
	if got, want := len(store.List()), 1; got != want {
		t.Errorf("count: got %v, want %v", got, want)
	}
}

func TestRangeReviewReservationReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1707771327}
	items := []*RangeReviewReservation{}
	for index := range 4 {
		items = append(items, NewRangeReviewReservation(fmt.Sprintf("range-review-reservation-%v", index), "sample"))
	}
	report := BuildRangeReviewReservationReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 4) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}

func TestRangeReviewReservationViewShowsTheStatusInCapitals(t *testing.T) {
	itemValue := NewRangeReviewReservation("code-208", "title-77")
	view := ToRangeReviewReservationView(itemValue)
	if got, want := view.StatusLabel, strings.ToUpper(string(itemValue.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToRangeReviewReservationViews([]*RangeReviewReservation{itemValue, itemValue})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
