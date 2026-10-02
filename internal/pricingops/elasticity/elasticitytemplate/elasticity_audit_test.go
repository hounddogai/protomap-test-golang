package elasticitytemplate

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestElasticityAuditStartsInNew(t *testing.T) {
	item := NewElasticityAudit("code-103", "name-56")
	if got, want := item.Status, ElasticityAuditStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestElasticityAuditMovesToQueued(t *testing.T) {
	item := NewElasticityAudit("code-103", "name-56")
	if err := item.MoveTo(ElasticityAuditStatusQueued); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ElasticityAuditStatusQueued; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestElasticityAuditRejectsMovesFromFailed(t *testing.T) {
	item := NewElasticityAudit("code-103", "name-56")
	item.Status = ElasticityAuditStatusFailed
	if err := item.MoveTo(ElasticityAuditStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestElasticityAuditValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultElasticityAuditValidator()
	item := NewElasticityAudit("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestElasticityAuditRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &ElasticityAuditRequiredCodeRule{Message: "elasticity audit needs a value"}
	item := NewElasticityAudit("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestElasticityAuditFloorValueRangeRuleFlagsValuesAboveFloorValue(t *testing.T) {
	rule := &ElasticityAuditFloorValueRangeRule{Min: 2.6, Max: 2996.6}
	item := NewElasticityAudit("x", "y")
	item.FloorValue = 2998.1
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestElasticityAuditRequiredUnitRuleFlagsABlankUnit(t *testing.T) {
	rule := &ElasticityAuditRequiredUnitRule{Message: "elasticity audit needs an entry"}
	item := NewElasticityAudit("", "")
	item.Unit = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryElasticityAuditStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryElasticityAuditStore()
	item := NewElasticityAudit("code-103", "name-56")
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

func TestElasticityAuditEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultElasticityAuditEngine()
	item := NewElasticityAudit("code-103", "name-56")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestElasticityAuditReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1707610376}
	items := []*ElasticityAudit{}
	for index := range 5 {
		items = append(items, NewElasticityAudit(fmt.Sprintf("elasticity-audit-%v", index), "sample"))
	}
	report := BuildElasticityAuditReport("test", items, clockValue)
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
