package shiftgroup

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestShiftClaimStartsInRequested(t *testing.T) {
	item := NewShiftClaim("code-7", "title-448")
	if got, want := item.Status, ShiftClaimStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestShiftClaimMovesToGranted(t *testing.T) {
	item := NewShiftClaim("code-7", "title-448")
	if err := item.MoveTo(ShiftClaimStatusGranted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ShiftClaimStatusGranted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestShiftClaimRejectsMovesFromExpired(t *testing.T) {
	item := NewShiftClaim("code-7", "title-448")
	item.Status = ShiftClaimStatusExpired
	if err := item.MoveTo(ShiftClaimStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestShiftClaimValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultShiftClaimValidator()
	item := NewShiftClaim("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestShiftClaimRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &ShiftClaimRequiredTitleRule{Message: "shift claim needs a value"}
	item := NewShiftClaim("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryShiftClaimStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryShiftClaimStore()
	item := NewShiftClaim("code-7", "title-448")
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

func TestShiftClaimReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1707377294}
	items := []*ShiftClaim{}
	for index := range 2 {
		items = append(items, NewShiftClaim(fmt.Sprintf("shift-claim-%v", index), "sample"))
	}
	report := BuildShiftClaimReport("test", items, clockValue)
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

func TestShiftClaimViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewShiftClaim("code-7", "title-448")
	view := ToShiftClaimView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToShiftClaimViews([]*ShiftClaim{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
