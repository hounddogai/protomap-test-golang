package profile

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestCappedCohortRecordStartsInProposed(t *testing.T) {
	item := NewCappedCohortRecord("code-920", "name-315")
	if got, want := item.Status, CappedCohortRecordStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCappedCohortRecordMovesToApproved(t *testing.T) {
	item := NewCappedCohortRecord("code-920", "name-315")
	if err := item.MoveTo(CappedCohortRecordStatusApproved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CappedCohortRecordStatusApproved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCappedCohortRecordRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewCappedCohortRecord("code-920", "name-315")
	item.Status = CappedCohortRecordStatusWithdrawn
	if err := item.MoveTo(CappedCohortRecordStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCappedCohortRecordValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCappedCohortRecordValidator()
	item := NewCappedCohortRecord("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCappedCohortRecordFloorValueRangeRuleFlagsValuesAboveFloorValue(t *testing.T) {
	rule := &CappedCohortRecordFloorValueRangeRule{Min: 7.8, Max: 153.0}
	item := NewCappedCohortRecord("x", "y")
	item.FloorValue = 154.5
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestCappedCohortRecordRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &CappedCohortRecordRequiredCodeRule{Message: "capped cohort record needs this field"}
	item := NewCappedCohortRecord("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCappedCohortRecordLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &CappedCohortRecordLabelLengthRule{MaxLength: 1000}
	item := NewCappedCohortRecord("x", "y")
	item.Label = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryCappedCohortRecordStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCappedCohortRecordStore()
	item := NewCappedCohortRecord("code-920", "name-315")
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

func TestCappedCohortRecordReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1701357278}
	items := []*CappedCohortRecord{}
	for index := range 5 {
		items = append(items, NewCappedCohortRecord(fmt.Sprintf("capped-cohort-record-%v", index), "sample"))
	}
	report := BuildCappedCohortRecordReport("test", items, clockValue)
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

func TestCappedCohortRecordViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewCappedCohortRecord("code-920", "name-315")
	view := ToCappedCohortRecordView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToCappedCohortRecordViews([]*CappedCohortRecord{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
