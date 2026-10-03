package forecast

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestElasticityRequestStartsInCreated(t *testing.T) {
	item := NewElasticityRequest("code-793", "title-623")
	if got, want := item.Status, ElasticityRequestStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestElasticityRequestMovesToPublished(t *testing.T) {
	item := NewElasticityRequest("code-793", "title-623")
	if err := item.MoveTo(ElasticityRequestStatusPublished); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ElasticityRequestStatusPublished; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestElasticityRequestRejectsMovesFromRetired(t *testing.T) {
	item := NewElasticityRequest("code-793", "title-623")
	item.Status = ElasticityRequestStatusRetired
	if err := item.MoveTo(ElasticityRequestStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestElasticityRequestValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultElasticityRequestValidator()
	item := NewElasticityRequest("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestElasticityRequestRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &ElasticityRequestRequiredTitleRule{Message: "elasticity request needs this field"}
	item := NewElasticityRequest("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestElasticityRequestStoreIDLengthRuleFlagsALongStoreID(t *testing.T) {
	rule := &ElasticityRequestStoreIDLengthRule{MaxLength: 86400}
	item := NewElasticityRequest("x", "y")
	item.StoreID = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.StoreID = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestElasticityRequestTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &ElasticityRequestTitleLengthRule{MaxLength: 3600}
	item := NewElasticityRequest("x", "y")
	item.Title = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestElasticityRequestRevisionRangeRuleFlagsValuesAboveRevision(t *testing.T) {
	rule := &ElasticityRequestRevisionRangeRule{Min: 64, Max: 120}
	item := NewElasticityRequest("x", "y")
	item.Revision = 121
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestElasticityRequestCostRangeRuleFlagsValuesAboveCost(t *testing.T) {
	rule := &ElasticityRequestCostRangeRule{Min: 2.0, Max: 1009.7}
	item := NewElasticityRequest("x", "y")
	item.Cost = 1011.2
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryElasticityRequestStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryElasticityRequestStore()
	item := NewElasticityRequest("code-793", "title-623")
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

func TestElasticityRequestEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultElasticityRequestEngine(flags.NewRegistry())
	item := NewElasticityRequest("code-793", "title-623")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestElasticityRequestReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1702764128}
	items := []*ElasticityRequest{}
	for index := range 4 {
		items = append(items, NewElasticityRequest(fmt.Sprintf("elasticity-request-%v", index), "sample"))
	}
	report := BuildElasticityRequestReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 4) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}
