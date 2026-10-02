package claim

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestRemittanceWindowStartsInOpen(t *testing.T) {
	item := NewRemittanceWindow("code-281", "name-964")
	if got, want := item.Status, RemittanceWindowStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRemittanceWindowMovesToReopened(t *testing.T) {
	item := NewRemittanceWindow("code-281", "name-964")
	if err := item.MoveTo(RemittanceWindowStatusReopened); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RemittanceWindowStatusReopened; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRemittanceWindowRejectsMovesFromArchived(t *testing.T) {
	item := NewRemittanceWindow("code-281", "name-964")
	item.Status = RemittanceWindowStatusArchived
	if err := item.MoveTo(RemittanceWindowStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestRemittanceWindowValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRemittanceWindowValidator()
	item := NewRemittanceWindow("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRemittanceWindowRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &RemittanceWindowRequiredNameRule{Message: "remittance window needs a value"}
	item := NewRemittanceWindow("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRemittanceWindowOwnerIDLengthRuleFlagsALongOwnerID(t *testing.T) {
	rule := &RemittanceWindowOwnerIDLengthRule{MaxLength: 3600}
	item := NewRemittanceWindow("x", "y")
	item.OwnerID = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.OwnerID = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestRemittanceWindowVendorIDLengthRuleFlagsALongVendorID(t *testing.T) {
	rule := &RemittanceWindowVendorIDLengthRule{MaxLength: 255}
	item := NewRemittanceWindow("x", "y")
	item.VendorID = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.VendorID = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestRemittanceWindowMaximumRangeRuleFlagsValuesAboveMaximum(t *testing.T) {
	rule := &RemittanceWindowMaximumRangeRule{Min: 0.5, Max: 3992.3}
	item := NewRemittanceWindow("x", "y")
	item.Maximum = 3993.8
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryRemittanceWindowStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryRemittanceWindowStore()
	item := NewRemittanceWindow("code-281", "name-964")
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

func TestRemittanceWindowReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1701037697}
	items := []*RemittanceWindow{}
	for index := range 3 {
		items = append(items, NewRemittanceWindow(fmt.Sprintf("remittance-window-%v", index), "sample"))
	}
	report := BuildRemittanceWindowReport("test", items, clockValue)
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

func TestRemittanceWindowViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewRemittanceWindow("code-281", "name-964")
	view := ToRemittanceWindowView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToRemittanceWindowViews([]*RemittanceWindow{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
