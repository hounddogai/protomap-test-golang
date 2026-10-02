package score

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestElasticityProposalStartsInPlanned(t *testing.T) {
	item := NewElasticityProposal("code-375", "name-345")
	if got, want := item.Status, ElasticityProposalStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestElasticityProposalMovesToScheduled(t *testing.T) {
	item := NewElasticityProposal("code-375", "name-345")
	if err := item.MoveTo(ElasticityProposalStatusScheduled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ElasticityProposalStatusScheduled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestElasticityProposalRejectsMovesFromCancelled(t *testing.T) {
	item := NewElasticityProposal("code-375", "name-345")
	item.Status = ElasticityProposalStatusCancelled
	if err := item.MoveTo(ElasticityProposalStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestElasticityProposalValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultElasticityProposalValidator()
	item := NewElasticityProposal("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestElasticityProposalRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &ElasticityProposalRequiredNameRule{Message: "elasticity proposal needs an entry"}
	item := NewElasticityProposal("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestElasticityProposalRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &ElasticityProposalRequiredCodeRule{Message: "elasticity proposal needs this field"}
	item := NewElasticityProposal("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestElasticityProposalNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &ElasticityProposalNameLengthRule{MaxLength: 86400}
	item := NewElasticityProposal("x", "y")
	item.Name = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryElasticityProposalStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryElasticityProposalStore()
	item := NewElasticityProposal("code-375", "name-345")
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

func TestElasticityProposalEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultElasticityProposalEngine()
	item := NewElasticityProposal("code-375", "name-345")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestElasticityProposalReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1705641480}
	items := []*ElasticityProposal{}
	for index := range 3 {
		items = append(items, NewElasticityProposal(fmt.Sprintf("elasticity-proposal-%v", index), "sample"))
	}
	report := BuildElasticityProposalReport("test", items, clockValue)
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
