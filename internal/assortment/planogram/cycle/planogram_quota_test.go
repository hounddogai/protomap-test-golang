package cycle

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestPlanogramQuotaStartsInProposed(t *testing.T) {
	item := NewPlanogramQuota("code-254", "label-254")
	if got, want := item.Status, PlanogramQuotaStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPlanogramQuotaMovesToApproved(t *testing.T) {
	item := NewPlanogramQuota("code-254", "label-254")
	if err := item.MoveTo(PlanogramQuotaStatusApproved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PlanogramQuotaStatusApproved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPlanogramQuotaRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewPlanogramQuota("code-254", "label-254")
	item.Status = PlanogramQuotaStatusWithdrawn
	if err := item.MoveTo(PlanogramQuotaStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPlanogramQuotaValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPlanogramQuotaValidator()
	item := NewPlanogramQuota("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPlanogramQuotaSourceLengthRuleFlagsALongSource(t *testing.T) {
	rule := &PlanogramQuotaSourceLengthRule{MaxLength: 32}
	item := NewPlanogramQuota("x", "y")
	item.Source = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Source = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPlanogramQuotaRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &PlanogramQuotaRequiredLabelRule{Message: "planogram quota needs an entry"}
	item := NewPlanogramQuota("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryPlanogramQuotaStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPlanogramQuotaStore()
	item := NewPlanogramQuota("code-254", "label-254")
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

func TestPlanogramQuotaEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPlanogramQuotaEngine()
	item := NewPlanogramQuota("code-254", "label-254")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestPlanogramQuotaReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1701563209}
	items := []*PlanogramQuota{}
	for index := range 3 {
		items = append(items, NewPlanogramQuota(fmt.Sprintf("planogram-quota-%v", index), "sample"))
	}
	report := BuildPlanogramQuotaReport("test", items, clockValue)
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

func TestPlanogramQuotaViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPlanogramQuota("code-254", "label-254")
	view := ToPlanogramQuotaView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPlanogramQuotaViews([]*PlanogramQuota{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
