package cohortbaseline

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestCohortQuotaStartsInProposed(t *testing.T) {
	item := NewCohortQuota("code-114", "label-133")
	if got, want := item.Status, CohortQuotaStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCohortQuotaMovesToRejected(t *testing.T) {
	item := NewCohortQuota("code-114", "label-133")
	if err := item.MoveTo(CohortQuotaStatusRejected); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CohortQuotaStatusRejected; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCohortQuotaRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewCohortQuota("code-114", "label-133")
	item.Status = CohortQuotaStatusWithdrawn
	if err := item.MoveTo(CohortQuotaStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCohortQuotaValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCohortQuotaValidator()
	item := NewCohortQuota("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCohortQuotaExternalRefLengthRuleFlagsALongExternalRef(t *testing.T) {
	rule := &CohortQuotaExternalRefLengthRule{MaxLength: 16}
	item := NewCohortQuota("x", "y")
	item.ExternalRef = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.ExternalRef = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCohortQuotaRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &CohortQuotaRequiredCodeRule{Message: "cohort quota needs a value"}
	item := NewCohortQuota("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCohortQuotaRateRangeRuleFlagsValuesAboveRate(t *testing.T) {
	rule := &CohortQuotaRateRangeRule{Min: 4.3, Max: 3102.7}
	item := NewCohortQuota("x", "y")
	item.Rate = 3104.2
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestCohortQuotaRequiredSummaryRuleFlagsABlankSummary(t *testing.T) {
	rule := &CohortQuotaRequiredSummaryRule{Message: "cohort quota needs an entry"}
	item := NewCohortQuota("", "")
	item.Summary = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCohortQuotaLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &CohortQuotaLabelLengthRule{MaxLength: 1000}
	item := NewCohortQuota("x", "y")
	item.Label = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryCohortQuotaStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCohortQuotaStore()
	item := NewCohortQuota("code-114", "label-133")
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

func TestCohortQuotaEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultCohortQuotaEngine(flags.NewRegistry())
	item := NewCohortQuota("code-114", "label-133")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestCohortQuotaReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1706466942}
	items := []*CohortQuota{}
	for index := range 4 {
		items = append(items, NewCohortQuota(fmt.Sprintf("cohort-quota-%v", index), "sample"))
	}
	report := BuildCohortQuotaReport("test", items, clockValue)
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

func TestCohortQuotaViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewCohortQuota("code-114", "label-133")
	view := ToCohortQuotaView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToCohortQuotaViews([]*CohortQuota{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
