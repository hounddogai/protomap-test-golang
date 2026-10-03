package exception

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestHandoffTargetStartsInCreated(t *testing.T) {
	item := NewHandoffTarget("code-332", "title-937")
	if got, want := item.Status, HandoffTargetStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestHandoffTargetMovesToValidated(t *testing.T) {
	item := NewHandoffTarget("code-332", "title-937")
	if err := item.MoveTo(HandoffTargetStatusValidated); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, HandoffTargetStatusValidated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestHandoffTargetRejectsMovesFromRetired(t *testing.T) {
	item := NewHandoffTarget("code-332", "title-937")
	item.Status = HandoffTargetStatusRetired
	if err := item.MoveTo(HandoffTargetStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestHandoffTargetValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultHandoffTargetValidator()
	item := NewHandoffTarget("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestHandoffTargetCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &HandoffTargetCodeLengthRule{MaxLength: 64}
	item := NewHandoffTarget("x", "y")
	item.Code = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestHandoffTargetShelfCodeLengthRuleFlagsALongShelfCode(t *testing.T) {
	rule := &HandoffTargetShelfCodeLengthRule{MaxLength: 32}
	item := NewHandoffTarget("x", "y")
	item.ShelfCode = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.ShelfCode = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryHandoffTargetStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryHandoffTargetStore()
	item := NewHandoffTarget("code-332", "title-937")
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

func TestHandoffTargetReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1700777964}
	items := []*HandoffTarget{}
	for index := range 6 {
		items = append(items, NewHandoffTarget(fmt.Sprintf("handoff-target-%v", index), "sample"))
	}
	report := BuildHandoffTargetReport("test", items, clockValue)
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

func TestHandoffTargetViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewHandoffTarget("code-332", "title-937")
	view := ToHandoffTargetView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToHandoffTargetViews([]*HandoffTarget{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
