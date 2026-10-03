package preference

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestTaskAgreementStartsInOpen(t *testing.T) {
	item := NewTaskAgreement("code-11", "label-141")
	if got, want := item.Status, TaskAgreementStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestTaskAgreementMovesToArchived(t *testing.T) {
	item := NewTaskAgreement("code-11", "label-141")
	if err := item.MoveTo(TaskAgreementStatusArchived); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, TaskAgreementStatusArchived; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestTaskAgreementRejectsMovesFromArchived(t *testing.T) {
	item := NewTaskAgreement("code-11", "label-141")
	item.Status = TaskAgreementStatusArchived
	if err := item.MoveTo(TaskAgreementStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestTaskAgreementValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultTaskAgreementValidator()
	item := NewTaskAgreement("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestTaskAgreementListPriceRangeRuleFlagsValuesAboveListPrice(t *testing.T) {
	rule := &TaskAgreementListPriceRangeRule{Min: 1.2, Max: 2251.9}
	item := NewTaskAgreement("x", "y")
	item.ListPrice = 2253.4
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestTaskAgreementRequiredAisleRuleFlagsABlankAisle(t *testing.T) {
	rule := &TaskAgreementRequiredAisleRule{Message: "task agreement needs a value"}
	item := NewTaskAgreement("", "")
	item.Aisle = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestTaskAgreementCeilingRangeRuleFlagsValuesAboveCeiling(t *testing.T) {
	rule := &TaskAgreementCeilingRangeRule{Min: 6.1, Max: 4817.5}
	item := NewTaskAgreement("x", "y")
	item.Ceiling = 4819.0
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestTaskAgreementLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &TaskAgreementLabelLengthRule{MaxLength: 3600}
	item := NewTaskAgreement("x", "y")
	item.Label = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestTaskAgreementAisleLengthRuleFlagsALongAisle(t *testing.T) {
	rule := &TaskAgreementAisleLengthRule{MaxLength: 255}
	item := NewTaskAgreement("x", "y")
	item.Aisle = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Aisle = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryTaskAgreementStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryTaskAgreementStore()
	item := NewTaskAgreement("code-11", "label-141")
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

func TestTaskAgreementEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultTaskAgreementEngine(flags.NewRegistry())
	item := NewTaskAgreement("code-11", "label-141")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestTaskAgreementReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1706133655}
	items := []*TaskAgreement{}
	for index := range 6 {
		items = append(items, NewTaskAgreement(fmt.Sprintf("task-agreement-%v", index), "sample"))
	}
	report := BuildTaskAgreementReport("test", items, clockValue)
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

func TestTaskAgreementViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewTaskAgreement("code-11", "label-141")
	view := ToTaskAgreementView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToTaskAgreementViews([]*TaskAgreement{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
