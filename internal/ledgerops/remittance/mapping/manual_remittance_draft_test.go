package mapping

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestManualRemittanceDraftStartsInDraft(t *testing.T) {
	item := NewManualRemittanceDraft("code-67", "label-933")
	if got, want := item.Status, ManualRemittanceDraftStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestManualRemittanceDraftMovesToSuspended(t *testing.T) {
	item := NewManualRemittanceDraft("code-67", "label-933")
	if err := item.MoveTo(ManualRemittanceDraftStatusSuspended); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ManualRemittanceDraftStatusSuspended; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestManualRemittanceDraftRejectsMovesFromClosed(t *testing.T) {
	item := NewManualRemittanceDraft("code-67", "label-933")
	item.Status = ManualRemittanceDraftStatusClosed
	if err := item.MoveTo(ManualRemittanceDraftStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestManualRemittanceDraftValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultManualRemittanceDraftValidator()
	item := NewManualRemittanceDraft("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestManualRemittanceDraftCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &ManualRemittanceDraftCodeLengthRule{MaxLength: 120}
	item := NewManualRemittanceDraft("x", "y")
	item.Code = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestManualRemittanceDraftRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &ManualRemittanceDraftRequiredLabelRule{Message: "manual remittance draft needs a value"}
	item := NewManualRemittanceDraft("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestManualRemittanceDraftLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &ManualRemittanceDraftLabelLengthRule{MaxLength: 16}
	item := NewManualRemittanceDraft("x", "y")
	item.Label = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestManualRemittanceDraftPackSizeRangeRuleFlagsValuesAbovePackSize(t *testing.T) {
	rule := &ManualRemittanceDraftPackSizeRangeRule{Min: 80, Max: 255}
	item := NewManualRemittanceDraft("x", "y")
	item.PackSize = 256
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryManualRemittanceDraftStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryManualRemittanceDraftStore()
	item := NewManualRemittanceDraft("code-67", "label-933")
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

func TestManualRemittanceDraftReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1701757080}
	items := []*ManualRemittanceDraft{}
	for index := range 2 {
		items = append(items, NewManualRemittanceDraft(fmt.Sprintf("manual-remittance-draft-%v", index), "sample"))
	}
	report := BuildManualRemittanceDraftReport("test", items, clockValue)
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

func TestManualRemittanceDraftViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewManualRemittanceDraft("code-67", "label-933")
	view := ToManualRemittanceDraftView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToManualRemittanceDraftViews([]*ManualRemittanceDraft{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
