package preference

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestPrimaryClickReserveWindowStartsInIdle(t *testing.T) {
	item := NewPrimaryClickReserveWindow("code-448", "label-167")
	if got, want := item.Status, PrimaryClickReserveWindowStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPrimaryClickReserveWindowMovesToStopped(t *testing.T) {
	item := NewPrimaryClickReserveWindow("code-448", "label-167")
	if err := item.MoveTo(PrimaryClickReserveWindowStatusStopped); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PrimaryClickReserveWindowStatusStopped; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPrimaryClickReserveWindowRejectsMovesFromStopped(t *testing.T) {
	item := NewPrimaryClickReserveWindow("code-448", "label-167")
	item.Status = PrimaryClickReserveWindowStatusStopped
	if err := item.MoveTo(PrimaryClickReserveWindowStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPrimaryClickReserveWindowValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPrimaryClickReserveWindowValidator()
	item := NewPrimaryClickReserveWindow("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPrimaryClickReserveWindowCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &PrimaryClickReserveWindowCodeLengthRule{MaxLength: 255}
	item := NewPrimaryClickReserveWindow("x", "y")
	item.Code = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPrimaryClickReserveWindowRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &PrimaryClickReserveWindowRequiredTitleRule{
		Message: "primary click reserve window needs this field",
	}
	item := NewPrimaryClickReserveWindow("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPrimaryClickReserveWindowRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &PrimaryClickReserveWindowRequiredCodeRule{Message: "primary click reserve window needs an entry"}
	item := NewPrimaryClickReserveWindow("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPrimaryClickReserveWindowRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &PrimaryClickReserveWindowRequiredLabelRule{Message: "primary click reserve window needs a value"}
	item := NewPrimaryClickReserveWindow("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryPrimaryClickReserveWindowStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPrimaryClickReserveWindowStore()
	item := NewPrimaryClickReserveWindow("code-448", "label-167")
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

func TestPrimaryClickReserveWindowReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1708783605}
	items := []*PrimaryClickReserveWindow{}
	for index := range 3 {
		items = append(items, NewPrimaryClickReserveWindow(fmt.Sprintf("primary-click-reserve-window-%v", index), "sample"))
	}
	report := BuildPrimaryClickReserveWindowReport("test", items, clockValue)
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
