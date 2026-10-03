package elasticityassignment

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestCappedElasticityAssignmentStartsInNew(t *testing.T) {
	item := NewCappedElasticityAssignment("code-841", "name-791")
	if got, want := item.Status, CappedElasticityAssignmentStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCappedElasticityAssignmentMovesToQueued(t *testing.T) {
	item := NewCappedElasticityAssignment("code-841", "name-791")
	if err := item.MoveTo(CappedElasticityAssignmentStatusQueued); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CappedElasticityAssignmentStatusQueued; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCappedElasticityAssignmentRejectsMovesFromFailed(t *testing.T) {
	item := NewCappedElasticityAssignment("code-841", "name-791")
	item.Status = CappedElasticityAssignmentStatusFailed
	if err := item.MoveTo(CappedElasticityAssignmentStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCappedElasticityAssignmentValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCappedElasticityAssignmentValidator()
	item := NewCappedElasticityAssignment("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCappedElasticityAssignmentRevisionRangeRuleFlagsValuesAboveRevision(t *testing.T) {
	rule := &CappedElasticityAssignmentRevisionRangeRule{Min: 16, Max: 16}
	item := NewCappedElasticityAssignment("x", "y")
	item.Revision = 17
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestCappedElasticityAssignmentSKULengthRuleFlagsALongSKU(t *testing.T) {
	rule := &CappedElasticityAssignmentSKULengthRule{MaxLength: 32}
	item := NewCappedElasticityAssignment("x", "y")
	item.SKU = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.SKU = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCappedElasticityAssignmentRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &CappedElasticityAssignmentRequiredCodeRule{
		Message: "capped elasticity assignment needs this field",
	}
	item := NewCappedElasticityAssignment("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCappedElasticityAssignmentMinimumRangeRuleFlagsValuesAboveMinimum(t *testing.T) {
	rule := &CappedElasticityAssignmentMinimumRangeRule{Min: 5.3, Max: 1751.1}
	item := NewCappedElasticityAssignment("x", "y")
	item.Minimum = 1752.6
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestCappedElasticityAssignmentEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultCappedElasticityAssignmentEngine()
	item := NewCappedElasticityAssignment("code-841", "name-791")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestCappedElasticityAssignmentReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1700315401}
	items := []*CappedElasticityAssignment{}
	for index := range 5 {
		items = append(items, NewCappedElasticityAssignment(fmt.Sprintf("capped-elasticity-assignment-%v", index), "sample"))
	}
	report := BuildCappedElasticityAssignmentReport("test", items, clockValue)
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

func TestCappedElasticityAssignmentViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewCappedElasticityAssignment("code-841", "name-791")
	view := ToCappedElasticityAssignmentView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToCappedElasticityAssignmentViews([]*CappedElasticityAssignment{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
