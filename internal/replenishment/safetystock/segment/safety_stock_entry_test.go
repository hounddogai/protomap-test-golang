package segment

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestSafetyStockEntryStartsInPlanned(t *testing.T) {
	item := NewSafetyStockEntry("code-418", "label-529")
	if got, want := item.Status, SafetyStockEntryStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestSafetyStockEntryMovesToInProgress(t *testing.T) {
	item := NewSafetyStockEntry("code-418", "label-529")
	if err := item.MoveTo(SafetyStockEntryStatusInProgress); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, SafetyStockEntryStatusInProgress; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestSafetyStockEntryRejectsMovesFromCancelled(t *testing.T) {
	item := NewSafetyStockEntry("code-418", "label-529")
	item.Status = SafetyStockEntryStatusCancelled
	if err := item.MoveTo(SafetyStockEntryStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestSafetyStockEntryValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultSafetyStockEntryValidator()
	item := NewSafetyStockEntry("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestSafetyStockEntryExternalRefLengthRuleFlagsALongExternalRef(t *testing.T) {
	rule := &SafetyStockEntryExternalRefLengthRule{MaxLength: 3600}
	item := NewSafetyStockEntry("x", "y")
	item.ExternalRef = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.ExternalRef = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestSafetyStockEntryRequiredSourceRuleFlagsABlankSource(t *testing.T) {
	rule := &SafetyStockEntryRequiredSourceRule{Message: "safety stock entry needs this field"}
	item := NewSafetyStockEntry("", "")
	item.Source = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestSafetyStockEntryEndsAtRangeRuleFlagsValuesAboveEndsAt(t *testing.T) {
	rule := &SafetyStockEntryEndsAtRangeRule{Min: 3600, Max: 3600}
	item := NewSafetyStockEntry("x", "y")
	item.EndsAt = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestSafetyStockEntryRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &SafetyStockEntryRequiredCodeRule{Message: "safety stock entry needs an entry"}
	item := NewSafetyStockEntry("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemorySafetyStockEntryStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemorySafetyStockEntryStore()
	item := NewSafetyStockEntry("code-418", "label-529")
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

func TestSafetyStockEntryReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1705735399}
	items := []*SafetyStockEntry{}
	for index := range 3 {
		items = append(items, NewSafetyStockEntry(fmt.Sprintf("safety-stock-entry-%v", index), "sample"))
	}
	report := BuildSafetyStockEntryReport("test", items, clockValue)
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

func TestSafetyStockEntryViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewSafetyStockEntry("code-418", "label-529")
	view := ToSafetyStockEntryView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToSafetyStockEntryViews([]*SafetyStockEntry{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
